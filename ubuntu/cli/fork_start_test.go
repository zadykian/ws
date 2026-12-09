package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"net"
	"strings"
	"sync"
	"testing"

	"github.com/zadykian/ws/engine"
	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/cli/clitest"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
	"github.com/zadykian/ws/ubuntu/roles/fork/wire/wiretest"
)

// stopService answers start, list and stop. A stop with no force fails as a command still runs in
// the fork. It keeps each request that it read. A start or a stop of gone fails as no such fork, as
// of one that went since a list.
type stopService struct {
	mu    sync.Mutex
	calls []wire.Request
	list  []wire.Entry
}

func (s *stopService) listen(t *testing.T) string {
	return wiretest.Serve(t, s.answer)
}

func (s *stopService) answer(conn net.Conn, req wire.Request) {
	s.mu.Lock()
	s.calls = append(s.calls, req)
	s.mu.Unlock()
	var args wire.StopRequest
	_ = json.Unmarshal(req.Args, &args)
	var data any = wire.Entry{Name: args.Name, State: "stopped"}
	switch {
	case req.Op == wire.OpList:
		data = wire.ListReply{Forks: s.list}
	case args.Name == "gone":
		payload, _ := json.Marshal(wire.Fail{Code: "not-found", Exit: 66, Message: "no such fork"})
		_ = wire.WriteFrame(conn, wire.TypeFail, payload)
		return
	case req.Op == wire.OpStop && !args.Force:
		payload, _ := json.Marshal(wire.Fail{Code: "busy", Exit: wire.ExitRunning, Message: args.Name + " runs 1 commands of fork exec or fork run, which its stop ends"})
		_ = wire.WriteFrame(conn, wire.TypeFail, payload)
		return
	case req.Op == wire.OpStart:
		_ = wire.WriteFrame(conn, wire.TypeNote, []byte("fork: starting "+args.Name))
		data = wire.Entry{Name: args.Name, State: "running"}
	}
	raw, _ := json.Marshal(data)
	payload, _ := json.Marshal(wire.Reply{Data: raw})
	_ = wire.WriteFrame(conn, wire.TypeReply, payload)
}

// ops returns each call's operation and arguments, in their order.
func (s *stopService) ops() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []string
	for _, c := range s.calls {
		out = append(out, c.Op+" "+string(c.Args))
	}
	return strings.Join(out, "; ")
}

// runFork runs ws ubuntu guest fork with the console and the standard input.
func runFork(socket string, console *clitest.Console, stdin string, args ...string) (string, string, error) {
	p := clitest.Env()
	p.Console = console
	c := newForkCmd(p, socket)
	var out, errs bytes.Buffer
	c.SetArgs(args)
	c.SetIn(strings.NewReader(stdin))
	c.SetOut(&out)
	c.SetErr(&errs)
	err := c.Execute()
	return out.String(), errs.String(), err
}

// On a terminal stop asks where a command runs, and on yes stops the fork by force.
func TestForkStopAsksOnATerminal(t *testing.T) {
	svc := &stopService{}
	out, errs, err := runFork(svc.listen(t), &clitest.Console{Terminal: true}, "yes\n", "stop", "x")
	if err != nil || out != "fork: x is stopped\n" || !strings.Contains(errs, "x runs 1 commands") || !strings.Contains(errs, "Stop it all the same?") {
		t.Errorf("fork stop = %q, %q, %v", out, errs, err)
	}
	if got := svc.ops(); got != `stop {"name":"x"}; stop {"name":"x","force":true}` {
		t.Errorf("calls = %s, want the stop, then the stop by force", got)
	}
	svc = &stopService{}
	if _, _, err := runFork(svc.listen(t), &clitest.Console{Terminal: true}, "no\n", "stop", "x"); exitOf(err) != wire.ExitRunning || strings.Contains(svc.ops(), "force") {
		t.Errorf("no: err = %v, calls %s, want exit 4 and no force", err, svc.ops())
	}
}

// One reader serves each question, so each fork of a stop gets its own answer, and with no answer
// the fork runs on.
func TestForkStopAsksOfEachFork(t *testing.T) {
	svc := &stopService{}
	out, _, err := runFork(svc.listen(t), &clitest.Console{Terminal: true}, "yes\nyes\n", "stop", "x", "y")
	if err != nil || out != "fork: x is stopped\nfork: y is stopped\n" {
		t.Errorf("fork stop x y = %q, %v, want both stopped", out, err)
	}
	_, _, err = runFork(svc.listen(t), &clitest.Console{Terminal: true}, "", "stop", "x")
	if exitOf(err) != wire.ExitRunning || !strings.Contains(err.Error(), "no answer, so x runs on") {
		t.Errorf("fork stop x with no answer = %v, want exit 4 and x running on", err)
	}
}

// Off a terminal stop fails with exit 4, the service's words and --force, as an agent has none.
func TestForkStopOffATerminalNamesForce(t *testing.T) {
	svc := &stopService{}
	_, _, err := runFork(svc.listen(t), &clitest.Console{}, "yes\n", "stop", "x")
	if exitOf(err) != wire.ExitRunning || !strings.Contains(err.Error(), "x runs 1 commands") || !strings.Contains(err.Error(), "--force") {
		t.Errorf("fork stop = %v, want exit 4 that names --force", err)
	}
	if out, _, err := runFork(svc.listen(t), &clitest.Console{}, "", "stop", "--force", "x"); err != nil || out != "fork: x is stopped\n" {
		t.Errorf("fork stop --force = %q, %v", out, err)
	}
}

// Off a terminal stop goes past a fork that holds work, so --all stops the rest, and fails with
// exit 4 once, naming each fork that runs on.
func TestForkStopOffATerminalGoesPastARefusedFork(t *testing.T) {
	svc := &stopService{}
	_, _, err := runFork(svc.listen(t), &clitest.Console{}, "", "stop", "x", "y")
	if exitOf(err) != wire.ExitRunning || !strings.Contains(err.Error(), "x runs 1 commands") || !strings.Contains(err.Error(), "y runs 1 commands") {
		t.Errorf("fork stop x y = %v, want exit 4 that names both", err)
	}
	if ops := svc.ops(); strings.Count(ops, wire.OpStop) != 2 {
		t.Errorf("fork stop x y called %q, want a stop of each", ops)
	}
}

// stop goes on past a fork that fails for another cause too, then fails with that code, naming each
// fork. stop --all counts a fork gone since its list as stopped.
func TestForkStopGoesPastAFailedFork(t *testing.T) {
	svc := &stopService{list: []wire.Entry{{Name: "x", State: "running"}, {Name: "gone", State: "running"}, {Name: "y", State: "running"}}}
	sock := svc.listen(t)
	_, _, err := runFork(sock, &clitest.Console{}, "", "stop", "x", "gone", "y")
	if exitOf(err) != 66 || !strings.Contains(err.Error(), "x runs 1 commands") || !strings.Contains(err.Error(), "no such fork") || !strings.Contains(err.Error(), "y runs 1 commands") {
		t.Errorf("fork stop x gone y = %v, want exit 66 that names all three", err)
	}
	if out, err := runForks(t, sock, "stop", "--all", "--force"); err != nil || out != "fork: y is stopped\nfork: x is stopped\n" {
		t.Errorf("forks stop --all = %q, %v, want y and x stopped", out, err)
	}
}

// fork start prints the service's notes on stderr, and each fork once it runs.
func TestForkStartPrintsEachFork(t *testing.T) {
	svc := &stopService{}
	out, errs, err := runFork(svc.listen(t), &clitest.Console{}, "", "start", "x", "y")
	if err != nil || out != "fork: x runs\nfork: y runs\n" || errs != "fork: starting x\nfork: starting y\n" {
		t.Errorf("fork start = %q, %q, %v", out, errs, err)
	}
}

// start goes on past a fork that fails, as stop does, then fails with its code, naming it.
func TestForkStartGoesPastAFailedFork(t *testing.T) {
	svc := &stopService{}
	out, _, err := runFork(svc.listen(t), &clitest.Console{}, "", "start", "x", "gone", "y")
	if exitOf(err) != 66 || err == nil || !strings.Contains(err.Error(), "no such fork") || !strings.HasPrefix(out, "fork: x runs\nfork: y runs\n") {
		t.Errorf("fork start x gone y = %q, %v, want x and y started and exit 66", out, err)
	}
}

// The host's start and stop call root's socket, and stop --all takes each fork that runs, the
// deepest first.
func TestForksStartStopUseTheRootSocket(t *testing.T) {
	svc := &stopService{list: []wire.Entry{{Name: "a-1", State: "running"}, {Name: "a-2", State: "stopped"}, {Name: "a-1-1", State: "running"}}}
	sock := svc.listen(t)
	if out, err := runForks(t, sock, "start", "a-2"); err != nil || out != "fork: a-2 runs\n" {
		t.Errorf("forks start = %q, %v", out, err)
	}
	if out, err := runForks(t, sock, "stop", "--all", "--force"); err != nil || out != "fork: a-1-1 is stopped\nfork: a-1 is stopped\n" {
		t.Errorf("forks stop --all = %q, %v", out, err)
	}
	for _, args := range [][]string{{"stop"}, {"stop", "--all", "a-1"}} {
		if _, err := runForks(t, sock, args...); err == nil {
			t.Errorf("forks %q went well, want a refusal", args)
		}
	}
	c := newForksCmd(enginecli.Env{Machine: effecttest.NewMachine()}, sock, nil)
	c.SetArgs([]string{"stop", "a-1"})
	c.SetOut(&bytes.Buffer{})
	c.SetErr(&bytes.Buffer{})
	if err := c.Execute(); exitOf(err) != wire.ExitRunning {
		t.Errorf("forks stop with no console = %v, want exit 4", err)
	}
}

// exitOf is the exit code that err carries, or 0.
func exitOf(err error) int {
	var st engine.ExitStatus
	if errors.As(err, &st) {
		return st.Code
	}
	return 0
}
