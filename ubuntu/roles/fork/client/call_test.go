package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
)

// serve answers one connection at a socket in a short directory by answer, and returns the path.
func serve(t *testing.T, answer func(net.Conn, wire.Request)) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "fk")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	path := filepath.Join(dir, "fork.sock")
	ln, err := (&net.ListenConfig{}).Listen(t.Context(), "unix", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		frame, err := wire.ReadFrame(conn, wire.MaxRequest)
		if err != nil {
			return
		}
		var req wire.Request
		if wire.Decode(frame.Payload, &req) == nil {
			answer(conn, req)
		}
	}()
	return path
}

func reply(t *testing.T, conn net.Conn, data any) {
	t.Helper()
	raw, _ := json.Marshal(data)
	payload, _ := json.Marshal(wire.Reply{Data: raw})
	if err := wire.WriteFrame(conn, wire.TypeReply, payload); err != nil {
		t.Error(err)
	}
}

func TestListPrintsTheSubtree(t *testing.T) {
	sock := serve(t, func(conn net.Conn, req wire.Request) {
		if req.Op != wire.OpList {
			t.Errorf("op = %q", req.Op)
		}
		reply(t, conn, wire.ListReply{Forks: []wire.Entry{
			{Name: "a-1", Parent: "a", Label: "first", State: "running", Dir: "/forks/a-1", Depth: 1},
			{Name: "a-1-1", Parent: "a-1", State: "stopped", Depth: 2},
		}})
	})
	forks, err := List(t.Context(), sock)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := PrintList(&out, forks); err != nil {
		t.Fatal(err)
	}
	want := "a-1    a    first  running  /forks/a-1\na-1-1  a-1  -      stopped  -\n"
	if out.String() != want {
		t.Errorf("printed %q, want %q", out.String(), want)
	}
	var none bytes.Buffer
	if err := PrintList(&none, nil); err != nil || none.Len() != 0 {
		t.Errorf("no fork printed %q, %v", none.String(), err)
	}
}

// A label or a directory from a guest shows no control character on the host's terminal.
func TestPrintListReplacesControlCharacters(t *testing.T) {
	var out bytes.Buffer
	forks := []wire.Entry{{Name: "a-1", Parent: "a", Label: "x\x1b[2Jy\nfake\trow", State: "running", Dir: "/d\x00"}}
	if err := PrintList(&out, forks); err != nil {
		t.Fatal(err)
	}
	if got := out.String(); strings.Count(got, "\n") != 1 || strings.ContainsAny(got, "\x1b\x00") || strings.Contains(got, "\t") {
		t.Errorf("printed %q, want one line with no control character", got)
	}
}

// A missing socket is a fault, whether the guest lost its device or the service stopped: the call names both.
func TestNoHandleIsAFault(t *testing.T) {
	_, err := List(t.Context(), filepath.Join(t.TempDir(), "fork.sock"))
	if !errors.Is(err, ErrNoHandle) || !strings.Contains(err.Error(), "ws-forks.service is stopped") {
		t.Errorf("err = %v, want ErrNoHandle that names a stopped service as well as a lost device", err)
	}
}

// A socket that nothing listens at is a service that is down, which is no missing handle.
func TestADeadServiceIsNotAMissingHandle(t *testing.T) {
	sock := serve(t, func(net.Conn, wire.Request) {})
	if err := os.Remove(sock); err != nil {
		t.Fatal(err)
	}
	ln, err := (&net.ListenConfig{}).Listen(t.Context(), "unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	ln.(interface{ SetUnlinkOnClose(bool) }).SetUnlinkOnClose(false)
	_ = ln.Close()
	if _, err := List(t.Context(), sock); !errors.Is(err, ErrNoService) {
		t.Errorf("err = %v, want ErrNoService", err)
	}
}

func TestFailCarriesItsExit(t *testing.T) {
	sock := serve(t, func(conn net.Conn, _ wire.Request) {
		payload, _ := json.Marshal(wire.Fail{Code: "not-found", Message: "no such fork", Exit: 66})
		_ = wire.WriteFrame(conn, wire.TypeFail, payload)
	})
	_, err := List(t.Context(), sock)
	var e *Error
	if !errors.As(err, &e) || e.ExitCode() != 66 || err.Error() != "no such fork" {
		t.Errorf("err = %v, want the fail with exit 66", err)
	}
	if got := (&Error{}).ExitCode(); got != 1 {
		t.Errorf("a fail with no exit gives %d, want 1", got)
	}
}

func TestNotesGoToTheNotesWriterAndAServiceThatHangsUpIsAnError(t *testing.T) {
	sock := serve(t, func(conn net.Conn, _ wire.Request) {
		_ = wire.WriteFrame(conn, wire.TypeNote, []byte("waiting"))
		_ = wire.WriteFrame(conn, wire.TypeNote, []byte("still waiting"))
	})
	var notes bytes.Buffer
	err := Call(t.Context(), sock, wire.OpList, nil, nil, &notes)
	if err == nil || !strings.Contains(err.Error(), "no answer") || notes.String() != "waiting\nstill waiting\n" {
		t.Errorf("err = %v, notes %q", err, notes.String())
	}
}

func TestANoteOfACallHoldsNoControlCharacter(t *testing.T) {
	sock := serve(t, func(conn net.Conn, _ wire.Request) {
		_ = wire.WriteFrame(conn, wire.TypeNote, []byte("a\x1b[2Jb"))
		_ = wire.WriteFrame(conn, wire.TypeReply, []byte("{}"))
	})
	var notes bytes.Buffer
	if err := Call(t.Context(), sock, wire.OpList, nil, nil, &notes); err != nil || notes.String() != "a?[2Jb\n" {
		t.Errorf("err = %v, notes %q, want the escape as a question mark", err, notes.String())
	}
}

func TestACallEndsWhereItsContextDoes(t *testing.T) {
	sock := serve(t, func(conn net.Conn, _ wire.Request) {
		buf := make([]byte, 1)
		_, _ = conn.Read(buf)
	})
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := List(ctx, sock); !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v, want context.Canceled", err)
	}
}

// Create sends the label and the directory, and reads the fork that the service names.
func TestCreateSendsLabelAndDir(t *testing.T) {
	var got wire.CreateRequest
	sock := serve(t, func(conn net.Conn, req wire.Request) {
		if req.Op != wire.OpCreate || wire.Decode(req.Args, &got) != nil {
			t.Errorf("request %+v", req)
		}
		reply(t, conn, wire.CreateReply{Fork: wire.Entry{Name: "a-1", Parent: "a", Label: "fix"}, New: true})
	})
	r, err := Create(t.Context(), sock, "fix", "/src")
	if err != nil || r.Fork.Name != "a-1" || !r.New {
		t.Errorf("Create = %+v, %v", r, err)
	}
	if got != (wire.CreateRequest{Label: "fix", Dir: "/src"}) {
		t.Errorf("the service got %+v", got)
	}
}
