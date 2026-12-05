package cli

import (
	"context"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/zadykian/ws/engine/cli/clitest"
	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
)

// semService grants each sem.run at once and holds its slot until the client closes, and sends
// back what each request asked.
func semService(t *testing.T, asked chan<- wire.SemRunRequest) string {
	dir, err := os.MkdirTemp("", "fk")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	path := filepath.Join(dir, "s.sock")
	ln, err := (&net.ListenConfig{}).Listen(t.Context(), "unix", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			frame, _ := wire.ReadFrame(conn, wire.MaxRequest)
			var req wire.Request
			var args wire.SemRunRequest
			_ = json.Unmarshal(frame.Payload, &req)
			_ = json.Unmarshal(req.Args, &args)
			asked <- args
			_ = wire.WriteFrame(conn, wire.TypeGranted, nil)
			_, _ = conn.Read(make([]byte, 1))
			_ = conn.Close()
		}
	}()
	return path
}

// sem run holds NAME's slot while CMD, the words after the dash, runs here with TERM, and exits
// with CMD's code.
func TestSemRunTakesTheCommandAfterTheDash(t *testing.T) {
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

// NAME and a CMD after the dash are both needed: CMD's flags would else be ws's.
func TestSemRunWithoutACommandIsAUsageError(t *testing.T) {
	e := clitest.Env()
	for _, args := range [][]string{{"itest"}, {"itest", "--"}, {"itest", "make"}, {"--", "make"}, {"itest", "x", "--", "make"}} {
		status, _, errs := clitest.Run(e, []*cobra.Command{newSemCmd(e, "/nonexistent/s.sock")}, "", append([]string{"sem", "run"}, args...)...)
		if status != 2 || !strings.Contains(errs, "NAME, then --") {
			t.Errorf("sem run %q = %d, %q, want a usage error", args, status, errs)
		}
	}
}

// A name that WS_SEMAPHORES lacks exits 70, and CMD never runs.
func TestSemRunUnknownExitsWithTheFailsCode(t *testing.T) {
	sock := forkServer(t, wire.TypeFail, wire.Fail{Code: "sem-unknown", Message: `WS_SEMAPHORES names no semaphore "itset"`, Exit: 70})
	e := clitest.Env()
	status, _, errs := clitest.Run(e, []*cobra.Command{newSemCmd(e, sock)}, "", "sem", "run", "itset", "--", "make")
	if calls := e.Machine.(*effecttest.Machine).Calls; status != 70 || !strings.Contains(errs, "itset") || len(calls) != 0 {
		t.Errorf("status %d, errs %q, calls %q", status, errs, calls)
	}
}

func TestSemListPrintsTheService(t *testing.T) {
	sock := forkServer(t, wire.TypeReply, reply(t, wire.SemListReply{Semaphores: []wire.Semaphore{{Name: "itest", Count: 2}}}))
	e := clitest.Env()
	status, out, _ := clitest.Run(e, []*cobra.Command{newSemCmd(e, sock)}, "", "sem", "list")
	if status != 0 || out != "NAME   COUNT  HOLDERS  WAITERS\nitest  2      -        -\n" {
		t.Errorf("status %d, out %q", status, out)
	}
}
