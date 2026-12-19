package client

import (
	"context"
	"errors"
	"net"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
	"github.com/zadykian/ws/ubuntu/roles/fork/wire/wiretest"
)

// pipedOut is a pipe for Run's stdout: its reader, and its writer, which Run's Stdout takes. Both
// close at the test's end.
func pipedOut(t *testing.T) (r, w *os.File) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Close(); _ = w.Close() })
	return r, w
}

// readToInEnd reads the call's frames up to InEnd, and reports whether it came.
func readToInEnd(t *testing.T, conn net.Conn) bool {
	t.Helper()
	for {
		f, err := wire.ReadFrame(conn, wire.MaxData)
		if err != nil {
			t.Errorf("before InEnd: %v", err)
			return false
		}
		if f.Type == wire.TypeInEnd {
			return true
		}
	}
}

// closedWithin reports whether the client closes the connection within bound, as its read then
// ends by an error other than the deadline's.
func closedWithin(conn net.Conn, bound time.Duration) bool {
	_ = conn.SetReadDeadline(time.Now().Add(bound))
	_, err := wire.ReadFrame(conn, wire.MaxData)
	return err != nil && !errors.Is(err, os.ErrDeadlineExceeded)
}

// A caller whose stdout's reader goes, as an ssh's end takes it, ends the call long before ctx does,
// so the service ends the command. Before #2541 the call held to ctx's end.
func TestExecEndsWhereItsStdoutsReaderGoes(t *testing.T) {
	t.Parallel()
	r, w := pipedOut(t)
	closed := make(chan bool, 1)
	sock := wiretest.Serve(t, func(conn net.Conn, _ wire.Request) {
		_ = wire.WriteFrame(conn, wire.TypeStarted, nil)
		if !readToInEnd(t, conn) {
			closed <- false
			return
		}
		_ = r.Close()
		closed <- closedWithin(conn, 5*time.Second)
	})
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	start := time.Now()
	_, err := Run(ctx, sock, Exec{Request: wire.ExecRequest{Name: "fix"}, Stdin: strings.NewReader(""), Stdout: w})
	if took := time.Since(start); !errors.Is(err, ErrCallerGone) || took > 5*time.Second {
		t.Errorf("Run = %v after %v, want ErrCallerGone within 5s", err, took)
	}
	if !<-closed {
		t.Error("the service saw no close of the call")
	}
}

// A pipe whose reader stays watches the call to its reply, which ends it, and the command's output
// reaches the reader.
func TestExecToAPipeEndsByItsReply(t *testing.T) {
	t.Parallel()
	r, w := pipedOut(t)
	sock := wiretest.Serve(t, func(conn net.Conn, _ wire.Request) {
		_ = wire.WriteFrame(conn, wire.TypeStarted, nil)
		_ = wire.WriteFrame(conn, wire.TypeOut, []byte("o"))
		wiretest.Reply(conn, wire.ExecReply{Exit: 3})
	})
	exit, err := Run(t.Context(), sock, Exec{Request: wire.ExecRequest{Name: "fix"}, Stdin: strings.NewReader(""), Stdout: w})
	got := make([]byte, 1)
	n, _ := r.Read(got)
	if err != nil || exit != 3 || string(got[:n]) != "o" {
		t.Errorf("exit %d, %v, out %q, want exit 3 and o", exit, err, got[:n])
	}
}
