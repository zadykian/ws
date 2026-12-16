package cli

import (
	"context"
	"encoding/json"
	"net"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/spf13/cobra"

	"github.com/zadykian/ws/engine/cli/clitest"
	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
	"github.com/zadykian/ws/ubuntu/roles/fork/wire/wiretest"
)

// semService grants each sem.run at once and holds its slot until the client closes, and sends
// back what each request asked.
func semService(t *testing.T, asked chan<- wire.SemRunRequest) string {
	return wiretest.Serve(t, func(conn net.Conn, req wire.Request) {
		var args wire.SemRunRequest
		_ = json.Unmarshal(req.Args, &args)
		asked <- args
		_ = wire.WriteFrame(conn, wire.TypeGranted, nil)
		_, _ = conn.Read(make([]byte, 1))
	})
}

// sem run holds NAME's slot while CMD, the words after the dash, runs here with TERM, and exits
// with CMD's code.
func TestSemRunTakesTheCommandAfterTheDash(t *testing.T) {
	t.Parallel()
	asked := make(chan wire.SemRunRequest, 1)
	sock := semService(t, asked)
	e := clitest.WithEnv(clitest.Env(), map[string]string{"TERM": "xterm-256color"})
	m := e.Machine.(*effecttest.Machine)
	var env []string
	m.Streamers = map[string]effecttest.Streamer{"make -k test": func(_ context.Context, spec effect.StreamSpec) (int, error) {
		env = spec.Env
		_, _ = spec.Stdout.Write([]byte("ran\n"))
		return 3, nil
	}}
	status, out, errs := clitest.Run(e, []*cobra.Command{newSemCmd(e, sock)}, "", "sem", "run", "itest", "--", "make", "-k", "test")
	if status != 3 || out != "ran\n" || errs != "" {
		t.Errorf("status %d, out %q, errs %q", status, out, errs)
	}
	if got := <-asked; got.Name != "itest" || !slices.Equal(env, []string{"TERM=xterm-256color"}) {
		t.Errorf("asked %+v, env %q", got, env)
	}
}

// Once CMD runs, a terminal's HUP, INT and QUIT reach it as they reach ws. So ws leaves CMD to
// stop on its own, and TERM alone ends CMD by ws.
func TestSemRunLeavesTheTerminalsSignalsToTheCommand(t *testing.T) { //nolint:paralleltest // it sends a signal to its own process
	sock := semService(t, make(chan wire.SemRunRequest, 1))
	e := clitest.Env()
	var cut error
	e.Machine.(*effecttest.Machine).Streamers = map[string]effecttest.Streamer{"make": func(ctx context.Context, _ effect.StreamSpec) (int, error) {
		for _, sig := range []syscall.Signal{syscall.SIGHUP, syscall.SIGINT, syscall.SIGQUIT} {
			_ = syscall.Kill(syscall.Getpid(), sig)
		}
		select {
		case <-ctx.Done():
			cut = context.Cause(ctx)
		case <-time.After(200 * time.Millisecond):
		}
		_ = syscall.Kill(syscall.Getpid(), syscall.SIGTERM)
		select {
		case <-ctx.Done():
		case <-time.After(5 * time.Second):
		}
		return 143, ctx.Err()
	}}
	status, _, _ := clitest.Run(e, []*cobra.Command{newSemCmd(e, sock)}, "", "sem", "run", "itest", "--", "make")
	if cut != nil || status != 143 {
		t.Errorf("cut by %v, status %d, want TERM alone to end CMD, status 143", cut, status)
	}
}

// NAME and a CMD after the dash are both needed: CMD's flags would else be ws's.
func TestSemRunWithoutACommandIsAUsageError(t *testing.T) {
	t.Parallel()
	e := clitest.Env()
	for _, args := range [][]string{{"itest"}, {"itest", "--"}, {"itest", "make"}, {"--", "make"}, {"itest", "x", "--", "make"}} {
		status, _, errs := clitest.Run(e, []*cobra.Command{newSemCmd(e, "/nonexistent/s.sock")}, "", append([]string{"sem", "run"}, args...)...)
		if status != 2 || !strings.Contains(errs, "NAME, then --") {
			t.Errorf("sem run %q = %d, %q, want a usage error", args, status, errs)
		}
	}
}

// A name that WS_FORKS_SEMAPHORES lacks exits 70, and CMD never runs.
func TestSemRunUnknownExitsWithTheFailsCode(t *testing.T) {
	t.Parallel()
	sock := forkServer(t, wire.TypeFail, wire.Fail{Code: "sem-unknown", Message: `WS_FORKS_SEMAPHORES names no semaphore "itset"`, Exit: 70})
	e := clitest.Env()
	status, _, errs := clitest.Run(e, []*cobra.Command{newSemCmd(e, sock)}, "", "sem", "run", "itset", "--", "make")
	if calls := e.Machine.(*effecttest.Machine).Calls; status != 70 || !strings.Contains(errs, "itset") || len(calls) != 0 {
		t.Errorf("status %d, errs %q, calls %q", status, errs, calls)
	}
}

func TestSemListPrintsTheService(t *testing.T) {
	t.Parallel()
	sock := forkServer(t, wire.TypeReply, reply(t, wire.SemListReply{Semaphores: []wire.Semaphore{{Name: "itest", Count: 2}}}))
	e := clitest.Env()
	status, out, _ := clitest.Run(e, []*cobra.Command{newSemCmd(e, sock)}, "", "sem", "list")
	if status != 0 || out != "NAME   COUNT  HOLDERS  WAITERS\nitest  2      -        -\n" {
		t.Errorf("status %d, out %q", status, out)
	}
}
