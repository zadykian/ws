package client

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
	"github.com/zadykian/ws/ubuntu/roles/fork/wire/wiretest"
)

// fakeTerminal is a terminal of 24 rows and 80 columns, or the size of its last resize, that counts
// its raw modes.
type fakeTerminal struct {
	mu             sync.Mutex
	raws, restores int
	rows, cols     uint16
	changes        chan struct{}
}

func (f *fakeTerminal) Raw() (func() error, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.raws++
	return func() error {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.restores++
		return nil
	}, nil
}

func (f *fakeTerminal) Size() (uint16, uint16, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.rows == 0 {
		return 24, 80, nil
	}
	return f.rows, f.cols, nil
}

func (f *fakeTerminal) Resizes() (<-chan struct{}, func()) { return f.changes, func() {} }

// resize sets the size with no change sent, as one before Resizes subscribed.
func (f *fakeTerminal) resize(rows, cols uint16) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.rows, f.cols = rows, cols
}

// execOf reads an exec's request.
func execOf(t *testing.T, req wire.Request) wire.ExecRequest {
	var args wire.ExecRequest
	if req.Op != wire.OpExec || json.Unmarshal(req.Args, &args) != nil {
		t.Errorf("request %+v is no exec", req)
	}
	return args
}

// The client's stdin goes as In frames and one InEnd after Started, Out and Err go to their own
// streams, and the reply's exit code is Run's.
func TestExecCopiesStreamsAndExit(t *testing.T) {
	sock := wiretest.Serve(t, func(conn net.Conn, req wire.Request) {
		if args := execOf(t, req); args.TTY || args.Name != "fix" {
			t.Errorf("request %+v", args)
		}
		_ = wire.WriteFrame(conn, wire.TypeStarted, nil)
		var in []byte
		for {
			f, err := wire.ReadFrame(conn, wire.MaxData)
			if err != nil {
				t.Error(err)
				return
			}
			if f.Type == wire.TypeInEnd {
				break
			}
			in = append(in, f.Payload...)
		}
		_ = wire.WriteFrame(conn, wire.TypeOut, in)
		_ = wire.WriteFrame(conn, wire.TypeErr, []byte("e"))
		wiretest.Reply(conn, wire.ExecReply{Exit: 7})
	})
	var out, errs bytes.Buffer
	big := strings.Repeat("x", 3*wire.MaxData+5)
	exit, err := Run(t.Context(), sock, Exec{Request: wire.ExecRequest{Name: "fix"}, Stdin: strings.NewReader(big), Stdout: &out, Stderr: &errs})
	if err != nil || exit != 7 || out.String() != big || errs.String() != "e" {
		t.Errorf("exit %d, %v, out %d bytes, errs %q", exit, err, out.Len(), errs.String())
	}
}

// On a terminal the request takes its size, the terminal is raw after Started alone, a resize sends
// Size, and the terminal is restored at the reply.
func TestExecSendsSizeOnResize(t *testing.T) {
	term := &fakeTerminal{changes: make(chan struct{}, 1)}
	sock := wiretest.Serve(t, func(conn net.Conn, req wire.Request) {
		if args := execOf(t, req); !args.TTY || args.Rows != 24 || args.Cols != 80 {
			t.Errorf("request %+v", args)
		}
		term.mu.Lock()
		raws := term.raws
		term.mu.Unlock()
		if raws != 0 {
			t.Error("the terminal is raw before Started")
		}
		_ = wire.WriteFrame(conn, wire.TypeStarted, nil)
		term.changes <- struct{}{}
		for {
			f, err := wire.ReadFrame(conn, wire.MaxData)
			if err != nil {
				t.Error(err)
				return
			}
			if f.Type == wire.TypeSize {
				rows, cols, _ := wire.ParseSize(f.Payload)
				_ = wire.WriteFrame(conn, wire.TypeOut, fmt.Appendf(nil, "%d %d", rows, cols))
				break
			}
		}
		wiretest.Reply(conn, wire.ExecReply{})
	})
	var out bytes.Buffer
	pr, pw := net.Pipe()
	defer func() { _ = pw.Close() }()
	exit, err := Run(t.Context(), sock, Exec{Request: wire.ExecRequest{Name: "fix"}, Stdin: pr, Stdout: &out, Terminal: term})
	if err != nil || exit != 0 || out.String() != "24 80" || term.raws != 1 || term.restores != 1 {
		t.Errorf("exit %d, %v, out %q, raws %d, restores %d", exit, err, out.String(), term.raws, term.restores)
	}
}

// A resize while a stopped fork boots, before Started, reaches the fork as a Size once it starts.
func TestExecSendsASizeChangedBeforeStarted(t *testing.T) {
	term := &fakeTerminal{}
	sock := wiretest.Serve(t, func(conn net.Conn, req wire.Request) {
		execOf(t, req)
		term.resize(50, 200)
		_ = wire.WriteFrame(conn, wire.TypeStarted, nil)
		_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
		if f, err := wire.ReadFrame(conn, wire.MaxData); err != nil || f.Type != wire.TypeSize {
			t.Errorf("after Started: %v, frame %+v, want a Size", err, f)
		} else {
			rows, cols, _ := wire.ParseSize(f.Payload)
			_ = wire.WriteFrame(conn, wire.TypeOut, fmt.Appendf(nil, "%d %d", rows, cols))
		}
		wiretest.Reply(conn, wire.ExecReply{})
	})
	var out bytes.Buffer
	pr, pw := net.Pipe()
	defer func() { _ = pw.Close() }()
	if _, err := Run(t.Context(), sock, Exec{Request: wire.ExecRequest{Name: "fix"}, Stdin: pr, Stdout: &out, Terminal: term}); err != nil || out.String() != "50 200" {
		t.Errorf("%v, out %q, want the size of 50 rows and 200 columns", err, out.String())
	}
}

// A fail after Started restores the terminal, and is the service's.
func TestExecRestoresTheTerminal(t *testing.T) {
	term := &fakeTerminal{}
	sock := wiretest.Serve(t, func(conn net.Conn, _ wire.Request) {
		_ = wire.WriteFrame(conn, wire.TypeStarted, nil)
		wiretest.Fail(conn, wire.Fail{Code: "gone", Message: "no", Exit: 75})
	})
	pr, pw := net.Pipe()
	defer func() { _ = pw.Close() }()
	_, err := Run(t.Context(), sock, Exec{Request: wire.ExecRequest{Name: "fix"}, Stdin: pr, Terminal: term})
	var e *Error
	if !errors.As(err, &e) || e.ExitCode() != 75 || term.raws != 1 || term.restores != 1 {
		t.Errorf("%v, raws %d, restores %d", err, term.raws, term.restores)
	}
}

func TestExecWithNoHandleIsAFault(t *testing.T) {
	if _, err := Run(t.Context(), t.TempDir()+"/fork.sock", Exec{}); !errors.Is(err, ErrNoHandle) {
		t.Errorf("Run = %v, want ErrNoHandle", err)
	}
}

// With fork run --rm, Ended gives the terminal back before the Reply, which waits on the fork's
// removal.
func TestExecRestoresTheTerminalAtEnded(t *testing.T) {
	term := &fakeTerminal{}
	restores := func() int {
		term.mu.Lock()
		defer term.mu.Unlock()
		return term.restores
	}
	sock := wiretest.Serve(t, func(conn net.Conn, _ wire.Request) {
		_ = wire.WriteFrame(conn, wire.TypeStarted, nil)
		_ = wire.WriteFrame(conn, wire.TypeEnded, nil)
		for deadline := time.Now().Add(5 * time.Second); restores() == 0 && time.Now().Before(deadline); {
			time.Sleep(5 * time.Millisecond)
		}
		if restores() == 0 {
			t.Error("the terminal stays raw after Ended")
		}
		wiretest.Reply(conn, wire.ExecReply{Exit: 3})
	})
	pr, pw := net.Pipe()
	defer func() { _ = pw.Close() }()
	exit, err := Run(t.Context(), sock, Exec{Request: wire.ExecRequest{Name: "fix", Remove: true}, Stdin: pr, Terminal: term})
	if err != nil || exit != 3 || term.raws != 1 || restores() != 1 {
		t.Errorf("exit %d, %v, raws %d, restores %d", exit, err, term.raws, restores())
	}
}

// Check counts a fork's longest name, as fork run checks before the service names the fork: a
// request at the bound with that name passes, and one a byte past it fails.
func TestCheckCountsTheLongestName(t *testing.T) {
	base, _ := wire.Call(wire.OpExec, wire.ExecRequest{Name: strings.Repeat("a", wire.MaxName), Argv: []string{""}})
	at := strings.Repeat("x", wire.MaxRequest-len(base))
	if err := (Exec{Request: wire.ExecRequest{Argv: []string{at}}}).Check(); err != nil {
		t.Errorf("a request at the bound: %v", err)
	}
	if err := (Exec{Request: wire.ExecRequest{Argv: []string{at + "x"}}}).Check(); err == nil {
		t.Error("a request a byte past the bound passed")
	}
}
