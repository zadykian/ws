package cli

import (
	"context"
	"os/exec"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/macos/values"
)

// loginLine is ssh's command line for a login to target, as the test machine keys it. A login to
// main jumps through its host by a ProxyCommand whose ssh asks no more than the login's own.
func loginLine(target string) string {
	opts := "-o BatchMode=yes -o ConnectTimeout=5 "
	if strings.HasPrefix(target, "host.") {
		return "ssh " + opts + target + " true"
	}
	return "ssh " + opts + "-o ProxyCommand=ssh " + opts + "-W '[%h]:%p' host." + target + " " + target + " true"
}

// serversCheck runs ws macos servers check on serversFixture's two servers, ws and lab, whose
// logins each pass unless edit says otherwise.
func serversCheck(t *testing.T, edit func(m *effecttest.Machine), args ...string) (status int, stdout, stderr string) {
	t.Helper()
	m, _ := serversFixture()
	for _, target := range []string{"host.lab", "lab", "host.ws", "ws"} {
		m.Results[loginLine(target)] = effecttest.Result{}
	}
	if edit != nil {
		edit(m)
	}
	p := withEnv(fakeProcess(), map[string]string{"WS_SERVERS": "/e/servers"})
	p.Machine = m
	return runWs(p, append([]string{"macos", "servers", "check"}, args...)...)
}

func TestServersCheckLogsInToEachHostAndMain(t *testing.T) {
	t.Parallel()
	status, stdout, stderr := serversCheck(t, nil)
	want := "ws servers: checked\n"
	if status != 0 || stdout != want || stderr != "" {
		t.Errorf("status = %d, stdout = %q, stderr = %q; want 0, %q", status, stdout, stderr, want)
	}
}

// ssh refuses main's key where no login has trusted it yet, and says so last on its stderr.
func TestServersCheckNamesTheLoginThatFails(t *testing.T) {
	t.Parallel()
	status, stdout, _ := serversCheck(t, func(m *effecttest.Machine) {
		m.Results[loginLine("ws")] = effecttest.Result{Err: &exec.ExitError{
			Stderr: []byte("No ED25519 host key is known for main.host.ws and you have requested strict checking.\n" +
				"Host key verification failed.\n")}}
	})
	want := "fail ws: Host key verification failed.\n"
	if status != 1 || stdout != want {
		t.Errorf("status = %d, stdout = %q; want 1, %q", status, stdout, want)
	}
}

// A login with no stderr names ssh's error.
func TestServersCheckNamesAnErrorWithNoStderr(t *testing.T) {
	t.Parallel()
	status, stdout, _ := serversCheck(t, func(m *effecttest.Machine) {
		m.Results[loginLine("host.lab")] = effecttest.Result{Err: effecttest.ExitError(255)}
	})
	if status != 1 || !strings.Contains(stdout, "fail host.lab: exit status 255\n") {
		t.Errorf("status = %d, stdout = %q; want host.lab's exit status", status, stdout)
	}
}

// A refused file gives its server one failed line, which names the key, and the others still log in.
func TestServersCheckFailsARefusedServer(t *testing.T) {
	t.Parallel()
	status, stdout, _ := serversCheck(t, func(m *effecttest.Machine) {
		m.Files["/e/servers/lab/values.yml"] = []byte(values.Text("WS_TARGET", "moon"))
	})
	lines := strings.Split(strings.TrimSuffix(stdout, "\n"), "\n")
	if status != 1 || len(lines) != 1 || !strings.HasPrefix(lines[0], "fail lab: ") ||
		!strings.Contains(lines[0], "WS_TARGET") {
		t.Errorf("status = %d, stdout = %q; want 1, lab's refusal on one line, and ws's logins passed", status, stdout)
	}
}

func TestServersCheckRefusesAServerFlag(t *testing.T) {
	t.Parallel()
	status, stdout, stderr := serversCheck(t, nil, "--server", "ws")
	if want := "ws macos servers check: servers check takes no --server\n"; status != 1 || stdout != "" || stderr != want {
		t.Errorf("status = %d, stdout = %q, stderr = %q; want 1, %q", status, stdout, stderr, want)
	}
}

func TestServersCheckWithNoneSaysHowToAddOne(t *testing.T) {
	t.Parallel()
	p := withEnv(fakeProcess(), map[string]string{"WS_SERVERS": "/e/servers"})
	status, _, stderr := runWs(p, "macos", "servers", "check")
	if status != 1 || !strings.Contains(stderr, "no server in /e/servers: add one by ws macos servers add NAME") {
		t.Errorf("status = %d, stderr = %q", status, stderr)
	}
}

// hangingMachine answers each command once its context ends, as ssh does that a host leaves waiting.
type hangingMachine struct{ *effecttest.Machine }

func (hangingMachine) Run(ctx context.Context, _ string, _ ...string) ([]byte, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

// A login that gets no answer fails at its own deadline, well before its parent's.
func TestServersCheckStopsALoginAtItsDeadline(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	start := time.Now()
	got := login(ctx, hangingMachine{effecttest.NewMachine()}, "host.ws", "", 10*time.Millisecond)
	if want := "fail host.ws: no answer within 10ms"; got != want || time.Since(start) > 5*time.Second {
		t.Errorf("login = %q after %s, want %q at its own deadline", got, time.Since(start), want)
	}
}

// barrierMachine holds each command until as many as left held at first have started, or until its
// context ends, so logins run one by one never pass.
type barrierMachine struct {
	*effecttest.Machine
	left *atomic.Int32
	all  chan struct{}
}

func (b barrierMachine) Run(ctx context.Context, _ string, _ ...string) ([]byte, error) {
	if b.left.Add(-1) == 0 {
		close(b.all)
	}
	select {
	case <-b.all:
		return nil, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// Every login starts at once, so a host that hangs delays the others by its own deadline at most.
func TestServersCheckLogsInAtOnce(t *testing.T) {
	t.Parallel()
	m := barrierMachine{effecttest.NewMachine(), new(atomic.Int32), make(chan struct{})}
	m.left.Store(4)
	servers := []values.Server{{Name: "lab"}, {Name: "ws"}}
	if got := loginProblems(t.Context(), m, servers, 10*time.Second); len(got) != 0 {
		t.Errorf("loginProblems = %q, want none", got)
	}
}
