package cli

import (
	"context"
	"os/exec"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/internal/tailnet"
	"github.com/zadykian/ws/macos/roles/tailscale"
	"github.com/zadykian/ws/macos/values"
)

// sshOpts are the options that every login of the check and its jump pass first. ControlPath=none holds
// on both, as either would pass over a live connection after its key or path is lost.
const sshOpts = "ssh -o BatchMode=yes -o ConnectTimeout=5 -o ControlPath=none "

// pathLine is ssh's command line for a login to host.NAME at address and port, as the test machine
// keys it. mainLine is one to NAME, which jumps through its host by a ProxyCommand whose ssh asks no
// more than the login's own.
func pathLine(name, address, port string) string {
	return sshOpts + "-o HostName=" + address + " -o Port=" + port + " host." + name + " true"
}

func mainLine(name string) string {
	return sshOpts + "-o ProxyCommand=" + sshOpts + "-W '[%h]:%p' host." + name + " " + name + " true"
}

// The logins of serversFixture's two servers, each with a node at the same tailnet address. srv's
// public address is a router's, and lab's a VM's.
var (
	srvTailnet = pathLine("srv", "100.64.0.7", "22")
	srvPublic  = pathLine("srv", "203.0.113.7", "22000")
	srvMain    = mainLine("srv")
	labTailnet = pathLine("lab", "100.64.0.7", "22")
	labPublic  = pathLine("lab", "192.0.2.9", "22")
	labMain    = mainLine("lab")
)

// findSrv is ssh-keygen's search of known_hosts for srv's host, as findLab is lab's.
const findSrv = "ssh-keygen -F host.srv -f " + knownHosts

// proveHosts puts the keys of srv's and lab's hosts in m's known_hosts.
func proveHosts(m *effecttest.Machine) {
	m.Files[knownHosts] = []byte("host.srv " + olderKey + "\nhost.lab " + labKey + "\n")
	m.Results[findSrv] = effecttest.Result{Out: []byte("host.srv " + olderKey + "\n")}
	m.Results[findLab] = effecttest.Result{Out: []byte("host.lab " + labKey + "\n")}
}

// serversCheck runs ws macos servers check on serversFixture's two servers, srv and lab. Each has a
// node and its host's key in known_hosts, and its logins pass, unless edit says otherwise.
func serversCheck(t *testing.T, edit func(m *effecttest.Machine), args ...string) (status int, stdout, stderr string) {
	t.Helper()
	m, _ := serversFixture()
	m.Results[tailnetLine] = effecttest.Result{Out: nodesOf(
		tailnet.Peer{HostName: "srv", Online: true}, tailnet.Peer{HostName: "lab", Online: true})}
	for _, line := range []string{srvTailnet, srvPublic, srvMain, labTailnet, labPublic, labMain} {
		m.Results[line] = effecttest.Result{}
	}
	proveHosts(m)
	cardSigns(m)
	if edit != nil {
		edit(m)
	}
	p := withEnv(fakeProcess(), map[string]string{"WS_SERVERS": "/e/servers", "HOME": "/h"})
	p.Machine = m
	return runWs(p, append([]string{"macos", "servers", "check"}, args...)...)
}

// Each host's login by a path sets its address and port ahead of ssh's config. main's login goes
// as ssh's config says.
func TestServersCheckLogsInToEachHostByEachPathAndToMain(t *testing.T) {
	t.Parallel()
	var m *effecttest.Machine
	status, stdout, stderr := serversCheck(t, func(fake *effecttest.Machine) { m = fake })
	want := "ws servers: checked\n"
	if status != 0 || stdout != want || stderr != cardAsks {
		t.Errorf("status = %d, stdout = %q, stderr = %q; want 0, %q, %q", status, stdout, stderr, want, cardAsks)
	}
	signed := slices.Index(m.Calls, "run "+signLine)
	for _, line := range []string{srvTailnet, srvPublic, srvMain, labTailnet, labPublic, labMain} {
		if i := slices.Index(m.Calls, "run "+line); signed < 0 || i < signed {
			t.Errorf("no call ran %q after the card's signature, in %q", line, m.Calls)
		}
	}
}

// A router that lost its forward fails the public path alone, which the tailnet hides from ssh.
func TestServersCheckNamesThePathThatFails(t *testing.T) {
	t.Parallel()
	status, stdout, _ := serversCheck(t, func(m *effecttest.Machine) {
		m.Results[srvPublic] = effecttest.Result{Err: &exec.ExitError{
			Stderr: []byte("ssh: connect to host 203.0.113.7 port 22000: Connection refused\n")}}
	})
	want := "fail host.srv by the public address (203.0.113.7:22000): ssh: connect to host 203.0.113.7 port 22000: " +
		"Connection refused\n"
	if status != 1 || stdout != want {
		t.Errorf("status = %d, stdout = %q; want 1, %q", status, stdout, want)
	}
}

// A host that the app lists no node of fails its tailnet path, and still logs in by its public one.
func TestServersCheckFailsTheTailnetPathOfAHostWithNoNode(t *testing.T) {
	t.Parallel()
	var m *effecttest.Machine
	status, stdout, _ := serversCheck(t, func(fake *effecttest.Machine) {
		m = fake
		m.Results[tailnetLine] = effecttest.Result{Out: nodesOf(tailnet.Peer{HostName: "srv", Online: true})}
	})
	want := "fail host.lab by the tailnet: the Tailscale app lists no node of lab\n"
	if status != 1 || stdout != want {
		t.Errorf("status = %d, stdout = %q; want 1, %q", status, stdout, want)
	}
	if !slices.Contains(m.Calls, "run "+labPublic) || !slices.Contains(m.Calls, "run "+labMain) {
		t.Errorf("lab's public path or main went unchecked, in %q", m.Calls)
	}
}

// A host that nobody proved, or whose key is in doubt, gets one line that says what to do, and no
// login of its server's runs. The other server's logins still do.
func TestServersCheckSkipsTheLoginsOfAHostWithNoProvedKey(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name string
		find effecttest.Result
		want string
	}{
		{"no key", effecttest.Result{Err: exec.Command("sh", "-c", "exit 1").Run()}, "/h/.ssh/known_hosts holds no ed25519 key of it: " +
			"run ws macos servers enroll --server lab"},
		{"two keys", effecttest.Result{Out: []byte("host.lab " + labKey + "\nhost.lab " + olderKey + "\n")},
			"/h/.ssh/known_hosts holds host.lab: two ed25519 keys: keep the server's one"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			var m *effecttest.Machine
			status, stdout, stderr := serversCheck(t, func(fake *effecttest.Machine) {
				m = fake
				m.Results[findLab] = c.find
			})
			if want := "fail host.lab: " + c.want + "\n"; status != 1 || stdout != want {
				t.Errorf("status = %d, stdout = %q, stderr = %q; want 1, %q", status, stdout, stderr, want)
			}
			for _, line := range []string{labTailnet, labPublic, labMain} {
				if slices.Contains(m.Calls, "run "+line) {
					t.Errorf("a login of lab's ran: %q", line)
				}
			}
			for _, line := range []string{srvTailnet, srvPublic, srvMain} {
				if !slices.Contains(m.Calls, "run "+line) {
					t.Errorf("no call ran %q, in %q", line, m.Calls)
				}
			}
		})
	}
}

// ssh refuses main's key where no login has trusted it yet, and says so last on its stderr.
func TestServersCheckNamesTheLoginThatFails(t *testing.T) {
	t.Parallel()
	status, stdout, _ := serversCheck(t, func(m *effecttest.Machine) {
		m.Results[srvMain] = effecttest.Result{Err: &exec.ExitError{
			Stderr: []byte("No ED25519 host key is known for main.host.srv and you have requested strict checking.\n" +
				"Host key verification failed.\n")}}
	})
	want := "fail srv: Host key verification failed.\n"
	if status != 1 || stdout != want {
		t.Errorf("status = %d, stdout = %q; want 1, %q", status, stdout, want)
	}
}

// A login with no stderr names ssh's error.
func TestServersCheckNamesAnErrorWithNoStderr(t *testing.T) {
	t.Parallel()
	status, stdout, _ := serversCheck(t, func(m *effecttest.Machine) {
		m.Results[labTailnet] = effecttest.Result{Err: effecttest.ExitError(255)}
	})
	if want := "fail host.lab by the tailnet (100.64.0.7:22): exit status 255\n"; status != 1 || stdout != want {
		t.Errorf("status = %d, stdout = %q; want 1, %q", status, stdout, want)
	}
}

// A refused file gives its server one failed line, which names the key, and the others still log in.
func TestServersCheckFailsARefusedServer(t *testing.T) {
	t.Parallel()
	status, stdout, _ := serversCheck(t, func(m *effecttest.Machine) {
		m.Files["/e/servers/lab/values.yml"] = []byte(values.Text("WS_SLOT", "moon"))
	})
	lines := strings.Split(strings.TrimSuffix(stdout, "\n"), "\n")
	if status != 1 || len(lines) != 1 || !strings.HasPrefix(lines[0], "fail lab: ") ||
		!strings.Contains(lines[0], "WS_SLOT=moon") {
		t.Errorf("status = %d, stdout = %q; want 1, lab's refusal on one line, and srv's logins passed", status, stdout)
	}
}

func TestServersCheckRefusesAServerFlag(t *testing.T) {
	t.Parallel()
	status, stdout, stderr := serversCheck(t, nil, "--server", "srv")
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

// hangingMachine answers each group once its context ends, as ssh does that a host leaves waiting.
type hangingMachine struct{ *effecttest.Machine }

func (hangingMachine) RunGroup(ctx context.Context, _ string, _ ...string) ([]byte, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

// A login that gets no answer fails at its own deadline, well before its parent's.
func TestServersCheckStopsALoginAtItsDeadline(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	start := time.Now()
	l := pathLogin("host.srv", "the tailnet", "100.64.0.7", 22)
	got := login(ctx, hangingMachine{effecttest.NewMachine()}, l, 10*time.Millisecond)
	if want := "fail host.srv by the tailnet (100.64.0.7:22): no answer within 10ms"; got != want || time.Since(start) > 5*time.Second {
		t.Errorf("login = %q after %s, want %q at its own deadline", got, time.Since(start), want)
	}
}

// barrierMachine holds each ssh until as many as left held at first have started, or until its
// context ends, so logins run one by one never pass.
type barrierMachine struct {
	*effecttest.Machine
	left *atomic.Int32
	all  chan struct{}
}

func (b barrierMachine) RunGroup(ctx context.Context, _ string, _ ...string) ([]byte, error) {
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
	proved := effecttest.NewMachine()
	proveHosts(proved)
	m := barrierMachine{proved, new(atomic.Int32), make(chan struct{})}
	m.left.Store(6)
	nodes := effecttest.NewMachine()
	nodes.Results[tailnetLine] = effecttest.Result{Out: nodesOf(tailnet.Peer{HostName: "lab"}, tailnet.Peer{HostName: "srv"})}
	conf := values.Conf{PublicAddress: "203.0.113.7", PublicSSHPort: "22000"}
	servers := []values.Server{{Name: "lab", Conf: conf}, {Name: "srv", Conf: conf}}
	if got := loginProblems(t.Context(), m, "/h", servers, tailscale.Read(t.Context(), nodes), func() string { return "" }, 10*time.Second); len(got) != 0 {
		t.Errorf("loginProblems = %q, want none", got)
	}
}

// An address alone is the host's own, at port 22: the Mac's ssh config sets host.NAME's port to the
// router's public one.
func TestSSHTargetTakesPort22WithAnAddressAlone(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		address string
		port    int
		want    string
	}{
		{"", 0, "host.lab"},
		{"192.0.2.7", 0, "-o HostName=192.0.2.7 -o Port=22 host.lab"},
		{"192.0.2.7", 22022, "-o HostName=192.0.2.7 -o Port=22022 host.lab"},
		{"", 2222, "-o Port=2222 host.lab"},
	} {
		if got := strings.Join(sshTarget("host.lab", c.address, c.port), " "); got != c.want {
			t.Errorf("sshTarget(%q, %d) = %q, want %q", c.address, c.port, got, c.want)
		}
	}
}
