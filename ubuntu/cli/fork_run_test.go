package cli

import (
	"context"
	"encoding/json"
	"net"
	"os"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/cli/clitest"
	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
	"github.com/zadykian/ws/ubuntu/roles/fork/wire/wiretest"
)

// runService is a fork service that makes the fork lab-1, and runs each exec by writing its
// command's words and exiting with exit. It keeps each request.
type runService struct {
	mu       sync.Mutex
	creates  []wire.CreateRequest
	execs    []wire.ExecRequest
	exit     int
	existing bool
}

func (s *runService) listen(t *testing.T) string {
	return wiretest.Serve(t, s.answer)
}

func (s *runService) answer(conn net.Conn, req wire.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var data any
	switch req.Op {
	case wire.OpCreate:
		var args wire.CreateRequest
		_ = json.Unmarshal(req.Args, &args)
		s.creates = append(s.creates, args)
		data = wire.CreateReply{Fork: wire.Entry{Name: "lab-1"}, New: !s.existing}
	case wire.OpExec:
		var args wire.ExecRequest
		_ = json.Unmarshal(req.Args, &args)
		s.execs = append(s.execs, args)
		_ = wire.WriteFrame(conn, wire.TypeStarted, nil)
		words, _ := json.Marshal(args.Argv)
		_ = wire.WriteFrame(conn, wire.TypeOut, words)
		data = wire.ExecReply{Exit: s.exit}
	}
	wiretest.Reply(conn, data)
}

// fork run makes or takes the fork by its label for the directory, then runs CMD there, its flags
// its own, with TERM alone of the env.
func TestForkRunCreatesThenExecs(t *testing.T) {
	t.Parallel()
	s := &runService{}
	sock := s.listen(t)
	e := clitest.WithEnv(clitest.Env(), map[string]string{"TERM": "xterm-256color", "HOME": "/root"})
	status, out, errs := clitest.Run(e, []*cobra.Command{newForkCmd(e, sock)}, "", "fork", "run", "--label", "fix", "--dir", "src", "--", "make", "--label", "x")
	if status != 0 || out != `["make","--label","x"]` || errs != "fork: made lab-1\n" {
		t.Fatalf("status %d, out %q, errs %q", status, out, errs)
	}
	want := wire.ExecRequest{Name: "lab-1", Argv: []string{"make", "--label", "x"}, Dir: "/p/src", Term: "xterm-256color"}
	if len(s.creates) != 1 || s.creates[0] != (wire.CreateRequest{Label: "fix", Dir: "/p/src"}) || len(s.execs) != 1 || !reflect.DeepEqual(s.execs[0], want) {
		t.Errorf("creates %+v, execs %+v", s.creates, s.execs)
	}
}

// --rm asks the service to remove the new fork, which takes no label.
func TestForkRunRemovesANewFork(t *testing.T) {
	t.Parallel()
	s := &runService{}
	sock := s.listen(t)
	e := clitest.Env()
	status, _, errs := clitest.Run(e, []*cobra.Command{newForkCmd(e, sock)}, "", "fork", "run", "--rm", "--", "true")
	if status != 0 || errs != "fork: made lab-1\n" || len(s.creates) != 1 || s.creates[0].Label != "" || len(s.execs) != 1 || !s.execs[0].Remove {
		t.Errorf("status %d, errs %q, creates %+v, execs %+v, want an exec that removes its fork", status, errs, s.creates, s.execs)
	}
}

// A label may find a fork that another session made, so --rm with one is a usage error, before the
// service hears of it.
func TestForkRunRefusesToRemoveALabelledFork(t *testing.T) {
	t.Parallel()
	s := &runService{existing: true}
	sock := s.listen(t)
	e := clitest.Env()
	status, _, errs := clitest.Run(e, []*cobra.Command{newForkCmd(e, sock)}, "", "fork", "run", "--label", "x", "--rm", "--", "true")
	if status != 2 || !strings.Contains(errs, "a fork with a label stays") || !strings.Contains(errs, "fork run --help") {
		t.Errorf("status %d, errs %q, want exit 2 with the cause and a line on the help", status, errs)
	}
	if len(s.creates) != 0 || len(s.execs) != 0 {
		t.Errorf("creates %+v, execs %+v, want no request", s.creates, s.execs)
	}
}

// With no CMD the service runs a login shell, in the directory that ws runs in.
func TestForkRunDefaultsToALoginShell(t *testing.T) {
	t.Parallel()
	s := &runService{existing: true}
	sock := s.listen(t)
	e := clitest.Env()
	status, _, errs := clitest.Run(e, []*cobra.Command{newForkCmd(e, sock)}, "", "fork", "run")
	if status != 0 || errs != "" || len(s.execs) != 1 || len(s.execs[0].Argv) != 0 || s.execs[0].Dir != "/p" || s.execs[0].Term != "" {
		t.Errorf("status %d, errs %q, execs %+v", status, errs, s.execs)
	}
}

// The exit code is CMD's, with nothing of ws's own on stderr. CMD is what follows the --, as a
// ProxyCommand writes it.
func TestForkExitCodeIsCMDs(t *testing.T) {
	t.Parallel()
	s := &runService{exit: 7}
	sock := s.listen(t)
	e := clitest.Env()
	status, out, errs := clitest.Run(e, []*cobra.Command{newForkCmd(e, sock)}, "", "fork", "exec", "lab-1", "--", "false", "--")
	if status != 7 || out != `["false","--"]` || errs != "" || len(s.creates) != 0 || s.execs[0].Name != "lab-1" || s.execs[0].Dir != "" {
		t.Errorf("status %d, out %q, errs %q, creates %+v, execs %+v", status, out, errs, s.creates, s.execs)
	}
}

// A ProxyCommand's stdout loses its reader at its ssh's end. fork exec then ends the call, and exits
// 141 with no line, as a write to that pipe would.
func TestForkExecEndsWhereItsCallerGoes(t *testing.T) {
	t.Parallel()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = w.Close() }()
	sock := wiretest.Serve(t, func(conn net.Conn, _ wire.Request) {
		_ = wire.WriteFrame(conn, wire.TypeStarted, nil)
		for {
			if f, err := wire.ReadFrame(conn, wire.MaxData); err != nil || f.Type == wire.TypeInEnd {
				break
			}
		}
		_ = r.Close()
		_, _ = wire.ReadFrame(conn, wire.MaxData)
	})
	e := clitest.Env()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	var errs strings.Builder
	status := enginecli.Execute(ctx, enginecli.Root(e, newForkCmd(e, sock)), []string{"fork", "exec", "lab-1", "--", "nc", "127.0.0.1", "22"},
		strings.NewReader(""), w, &errs)
	if status != 141 || errs.String() != "" || ctx.Err() != nil {
		t.Errorf("status %d, errs %q, ctx %v, want 141 and no line before ctx's end", status, errs.String(), ctx.Err())
	}
}

// A terminal on stdin alone gets three streams apart, as a pseudo-terminal would send stderr and
// CRLF line ends to a redirected stdout.
func TestForkExecToARedirectTakesNoTerminal(t *testing.T) {
	t.Parallel()
	s := &runService{}
	sock := s.listen(t)
	e := clitest.Env()
	e.Console = &clitest.Console{Terminal: true}
	status, _, _ := clitest.Run(e, []*cobra.Command{newForkCmd(e, sock)}, "", "fork", "exec", "lab-1", "--", "true")
	if status != 0 || len(s.execs) != 1 || s.execs[0].TTY {
		t.Errorf("status %d, execs %+v", status, s.execs)
	}
}

// The guest's command fork runs ws's fork run, with its arguments whole.
func TestForkCommandRunsForkRun(t *testing.T) {
	t.Parallel()
	text, err := os.ReadFile("../roles/fork/files/fork")
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(text)), "\n")
	last := strings.Fields(lines[len(lines)-1])
	if len(last) != 7 || last[0] != "exec" || last[1] != "/usr/local/bin/ws" || last[6] != `"$@"` {
		t.Fatalf("the last line %q runs no ws with the arguments", last)
	}
	root := enginecli.Root(clitest.Env(), Command(clitest.Env()))
	if c, rest, err := root.Find(last[2:6]); err != nil || len(rest) != 0 || c.CommandPath() != "ws ubuntu guest fork run" {
		t.Errorf("%q finds %v, %q, %v", last[2:6], c, rest, err)
	}
}

// A command too long for the service's first frame fails as a usage error that names the bound,
// before a fork is made, so --rm leaves none behind.
func TestForkRunRefusesAnOverlongCommandBeforeCreate(t *testing.T) {
	t.Parallel()
	s := &runService{}
	sock := s.listen(t)
	e := clitest.Env()
	word := strings.Repeat("x", 100<<10)
	status, _, errs := clitest.Run(e, []*cobra.Command{newForkCmd(e, sock)}, "", "fork", "run", "--rm", "--", word, word, word)
	if status != wire.ExitUsage || len(s.creates) != 0 || !strings.Contains(errs, "262144") {
		t.Errorf("status %d, creates %+v, errs %.200q", status, s.creates, errs)
	}
}
