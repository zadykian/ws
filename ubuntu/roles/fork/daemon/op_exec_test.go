package daemon

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
	incusrole "github.com/zadykian/ws/ubuntu/roles/incus"
)

// streaming is the fake machine whose execs of a command in a scope play: the scope's unit is
// random, so no line of Streamers names it.
type streaming struct {
	*effecttest.Machine
	play  func(ctx context.Context, argv []string, spec effect.StreamSpec) (int, error)
	execs chan []string
}

func (s *streaming) Stream(ctx context.Context, spec effect.StreamSpec, name string, args ...string) (int, error) {
	if name == "incus" && slices.Contains(args, "systemd-run") {
		s.execs <- args
		return s.play(ctx, args, spec)
	}
	return s.Machine.Stream(ctx, spec, name, args...)
}

// execHost is a service on a's socket whose execs play, with room for running forks: the family
// runs three.
func execHost(t *testing.T, running int, play func(context.Context, []string, effect.StreamSpec) (int, error)) (*host, *streaming) {
	h := newHost(t, family(t), "a")
	s := &streaming{Machine: h.m, play: play, execs: make(chan []string, 4)}
	h.svc.M = s
	h.svc.Load = limitsOf(Limits{Running: running, Total: 16, Depth: 3, Idle: time.Minute, Keep: time.Hour})
	h.run(t)
	return h, s
}

// execCall runs an exec on the socket: it sends the request, then each of the frames, and returns
// what comes back, up to the reply or the fail.
func execCall(t *testing.T, sock string, req wire.ExecRequest, send ...wire.Frame) []wire.Frame {
	t.Helper()
	conn, err := net.DialTimeout("unix", sock, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	payload, err := wire.Call(wire.OpExec, req)
	if err != nil {
		t.Fatal(err)
	}
	if err := wire.WriteFrame(conn, wire.TypeRequest, payload); err != nil {
		t.Fatal(err)
	}
	for _, f := range send {
		if err := wire.WriteFrame(conn, f.Type, f.Payload); err != nil {
			t.Fatal(err)
		}
	}
	var got []wire.Frame
	for {
		f, err := wire.ReadFrame(conn, wire.MaxReply)
		if err != nil {
			return got
		}
		got = append(got, f)
		if f.Type == wire.TypeReply || f.Type == wire.TypeFail {
			return got
		}
	}
}

// streamed joins the payloads of the frames of t.
func streamed(frames []wire.Frame, t wire.Type) string {
	var b strings.Builder
	for _, f := range frames {
		if f.Type == t {
			b.Write(f.Payload)
		}
	}
	return b.String()
}

// exitOf reads the exit code of an exec's reply.
func exitOf(t *testing.T, frames []wire.Frame) int {
	t.Helper()
	last := frames[len(frames)-1]
	var reply wire.Reply
	var out wire.ExecReply
	if last.Type != wire.TypeReply || wire.Decode(last.Payload, &reply) != nil || json.Unmarshal(reply.Data, &out) != nil {
		t.Fatalf("frames %v end in no exec's reply", frames)
	}
	return out.Exit
}

func TestExecArgv(t *testing.T) {
	scope := "-- systemd-run --scope --quiet --collect --expand-environment=no --unit=ws-run-0 --"
	for _, c := range []struct {
		args wire.ExecRequest
		want string
	}{
		{wire.ExecRequest{Name: "a-1", Argv: []string{"make", "test"}, Dir: "/src", Term: "xterm-256color", TTY: true},
			"exec a-1 --cwd /src --env TERM=xterm-256color -t " + scope + " make test"},
		{wire.ExecRequest{Name: "a-1", Argv: []string{"cat"}}, "exec a-1 --cwd /root -T " + scope + " cat"},
		{wire.ExecRequest{Name: "a-1"}, "exec a-1 --cwd /root -T " + scope + " bash -l"},
	} {
		if got := strings.Join(execArgv(c.args, "ws-run-0"), " "); got != c.want {
			t.Errorf("argv = %q\nwant   %q", got, c.want)
		}
	}
}

// The command's standard input comes from In frames up to InEnd, its two output streams go back apart,
// and its exit code is the reply's. The directory goes to the fork's record before the command.
func TestExecRelaysStdinAndInEnd(t *testing.T) {
	h, s := execHost(t, 8, func(_ context.Context, _ []string, spec effect.StreamSpec) (int, error) {
		in, _ := io.ReadAll(spec.Stdin)
		_, _ = io.WriteString(spec.Stdout, "got "+string(in))
		_, _ = io.WriteString(spec.Stderr, "e")
		return 7, nil
	})
	set := `incus config set a-1 user.ws.dirs=["/forks/a-1","/tmp","/src"] user.ws.inrepo={"/src":true}`
	h.m.Results[set] = effecttest.Result{}
	h.m.Results[gitIn("a-1", "/src", "rev-parse", "--show-toplevel")] = effecttest.Result{Out: []byte("/src\n")}
	frames := execCall(t, h.sock("a"), wire.ExecRequest{Name: "first", Argv: []string{"cat"}, Dir: "/src"},
		wire.Frame{Type: wire.TypeIn, Payload: []byte("he")}, wire.Frame{Type: wire.TypeIn, Payload: []byte("llo")},
		wire.Frame{Type: wire.TypeInEnd})
	if frames[0].Type != wire.TypeStarted || streamed(frames, wire.TypeOut) != "got hello" || streamed(frames, wire.TypeErr) != "e" || exitOf(t, frames) != 7 {
		t.Errorf("frames = %q", frames)
	}
	if argv := <-s.execs; argv[1] != "a-1" || slices.Index(h.m.Calls, "run "+set) < 0 {
		t.Errorf("argv %q, calls %q, want a-1's exec after its record", argv, h.m.Calls)
	}
}

// A stopped fork starts before the command, and Started follows its boot.
func TestExecStartsAStoppedFork(t *testing.T) {
	h, _ := execHost(t, 8, func(_ context.Context, _ []string, spec effect.StreamSpec) (int, error) {
		_, _ = io.WriteString(spec.Stdout, "o")
		return 0, nil
	})
	h.svc.Parts = nil
	h.m.Results["incus start a-2"] = effecttest.Result{}
	h.m.Results["incus exec a-2 -- sh -c "+incusrole.ReadyScript] = effecttest.Result{}
	frames := execCall(t, h.sock("a"), wire.ExecRequest{Name: "a-2", Argv: []string{"true"}})
	started := slices.IndexFunc(frames, func(f wire.Frame) bool { return f.Type == wire.TypeStarted })
	out := slices.IndexFunc(frames, func(f wire.Frame) bool { return f.Type == wire.TypeOut })
	if started < 0 || out < started || exitOf(t, frames) != 0 || called(h.m.Calls, "run incus start a-2") < 0 {
		t.Errorf("frames = %q, calls %q", frames, h.m.Calls)
	}
}

// A start past WS_FORKS running is refused before incus start, and a fork whose command never ran
// stays, whatever the removal asked.
func TestExecRefusesAStartPastRunning(t *testing.T) {
	h, _ := execHost(t, 3, nil)
	f := failOf(t, execCall(t, h.sock("a"), wire.ExecRequest{Name: "a-2", Remove: true}))
	if f.Code != "running" || f.Exit != wire.ExitTempFail || called(h.m.Calls, "run incus start") >= 0 || called(h.m.Calls, "run incus delete") >= 0 {
		t.Errorf("fail %+v, calls %q", f, h.m.Calls)
	}
}

// A client that closes ends the command, and its exec counts open no more.
func TestExecEndsWhenTheClientCloses(t *testing.T) {
	ended := make(chan struct{})
	h, s := execHost(t, 8, func(ctx context.Context, _ []string, _ effect.StreamSpec) (int, error) {
		<-ctx.Done()
		close(ended)
		return -1, ctx.Err()
	})
	conn, err := net.Dial("unix", h.sock("a"))
	if err != nil {
		t.Fatal(err)
	}
	payload, _ := wire.Call(wire.OpExec, wire.ExecRequest{Name: "a-1"})
	if err := wire.WriteFrame(conn, wire.TypeRequest, payload); err != nil {
		t.Fatal(err)
	}
	<-s.execs
	if n := h.svc.OpenExecs("a-1"); n != 1 {
		t.Errorf("open execs = %d while the command runs", n)
	}
	_ = conn.Close()
	select {
	case <-ended:
	case <-time.After(5 * time.Second):
		t.Fatal("the command ran on after its client closed")
	}
	deadline := time.Now().Add(5 * time.Second)
	for h.svc.OpenExecs("a-1") > 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if n := h.svc.OpenExecs("a-1"); n != 0 {
		t.Errorf("open execs = %d after the end", n)
	}
}

// With Remove, the fork goes once its command ends, and the exit code stays the command's. A fork
// that holds forks stays, and the client hears why.
func TestExecWithRemoveRemovesAfterTheExit(t *testing.T) {
	h, _ := execHost(t, 8, func(context.Context, []string, effect.StreamSpec) (int, error) { return 3, nil })
	h.svc.Parts = nil
	h.m.Results["incus stop a-1-1"] = effecttest.Result{}
	h.m.Results["incus delete --force a-1-1"] = effecttest.Result{}
	h.m.Results["rm -rf -- "+h.dir+"/a-1-1"] = effecttest.Result{}
	frames := execCall(t, h.sock("a"), wire.ExecRequest{Name: "a-1-1", Argv: []string{"true"}, Remove: true})
	if exitOf(t, frames) != 3 || called(h.m.Calls, "run incus delete --force a-1-1") < 0 {
		t.Errorf("frames %q, calls %q, want exit 3 and a-1-1 removed", frames, h.m.Calls)
	}
	frames = execCall(t, h.sock("a"), wire.ExecRequest{Name: "a-1", Argv: []string{"true"}, Remove: true})
	if exitOf(t, frames) != 3 || !strings.Contains(streamed(frames, wire.TypeNote), "a-1 was not removed") || called(h.m.Calls, "run incus delete --force a-1 ") >= 0 {
		t.Errorf("frames %q, want a-1 kept with a note", frames)
	}
}

// A request that incus exec would not take whole is refused before any start.
func TestExecRefusesABadRequest(t *testing.T) {
	for i, req := range []wire.ExecRequest{
		{Name: "a-1", Dir: "src"},
		{Name: "a-1", Term: "xterm\n"},
		{Name: "a-1", Argv: []string{"a\x00b"}},
		{Name: "a-1", Argv: make([]string, wire.MaxArgv+1)},
		{Name: "a-1", Argv: []string{strings.Repeat("x", 128<<10)}},
	} {
		if err := checkExec(req); err == nil {
			t.Errorf("case %d passed", i)
		}
	}
	if err := checkExec(wire.ExecRequest{Name: "a-1", Argv: []string{strings.Repeat("x", 128<<10-1)}}); err != nil {
		t.Errorf("a word of 128 KiB less one byte: %v", err)
	}
}

// On a terminal the command has one stream out, its first size from the request, and each Size
// frame as a resize.
func TestExecSendsSizesToTheTerminal(t *testing.T) {
	h, _ := execHost(t, 8, func(ctx context.Context, _ []string, spec effect.StreamSpec) (int, error) {
		if spec.TTY == nil || spec.Stderr != nil || spec.TTY.Rows != 24 || spec.TTY.Cols != 80 {
			return 1, nil
		}
		select {
		case size := <-spec.TTY.Resize:
			_, _ = fmt.Fprintf(spec.Stdout, "%d %d", size[0], size[1])
			return 0, nil
		case <-ctx.Done():
			return -1, ctx.Err()
		}
	})
	frames := execCall(t, h.sock("a"), wire.ExecRequest{Name: "a-1", TTY: true, Rows: 24, Cols: 80},
		wire.Frame{Type: wire.TypeSize, Payload: wire.SizePayload(50, 132)})
	if exitOf(t, frames) != 0 || streamed(frames, wire.TypeOut) != "50 132" {
		t.Errorf("frames = %q", frames)
	}
}
