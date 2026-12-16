package client

import (
	"bytes"
	"errors"
	"net"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
	"github.com/zadykian/ws/ubuntu/roles/fork/wire/wiretest"
)

// lines is a writer that two goroutines may share.
type lines struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (l *lines) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.Write(p)
}

func (l *lines) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.String()
}

// The command runs once the slot is granted, after the notes of the wait, and its code is Hold's.
// The connection closes at its end, which frees the slot.
func TestSemRunRunsAfterGrantAndExitsWithItsCode(t *testing.T) {
	t.Parallel()
	granted, closed := make(chan struct{}), make(chan struct{})
	sock := wiretest.Serve(t, func(conn net.Conn, req wire.Request) {
		if req.Op != wire.OpSemRun || string(req.Args) != `{"name":"itest"}` {
			t.Errorf("request %+v", req)
		}
		_ = wire.WriteFrame(conn, wire.TypeNote, []byte("waiting for itest: held by ci"))
		close(granted)
		_ = wire.WriteFrame(conn, wire.TypeGranted, nil)
		_, _ = conn.Read(make([]byte, 1))
		close(closed)
	})
	notes := &lines{}
	exit, err := Hold(t.Context(), sock, "itest", notes, func() (int, error) {
		select {
		case <-granted:
		default:
			t.Error("the command ran before the grant")
		}
		select {
		case <-closed:
			t.Error("the lease ended before the command did")
		case <-time.After(20 * time.Millisecond):
		}
		return 3, nil
	})
	if exit != 3 || err != nil || notes.String() != "sem: waiting for itest: held by ci\n" {
		t.Errorf("exit %d, %v, notes %q", exit, err, notes)
	}
	select {
	case <-closed:
	case <-time.After(5 * time.Second):
		t.Error("the connection stayed open past the command")
	}
}

// A name that WS_FORKS_SEMAPHORES lacks fails with its exit code, and the command never runs.
func TestSemRunUnknownRunsNothing(t *testing.T) {
	t.Parallel()
	sock := wiretest.Serve(t, func(conn net.Conn, _ wire.Request) {
		wiretest.Fail(conn, wire.Fail{Code: "sem-unknown", Message: "no such semaphore", Exit: 70})
	})
	ran := false
	_, err := Hold(t.Context(), sock, "nosuch", nil, func() (int, error) { ran = true; return 0, nil })
	var e *Error
	if !errors.As(err, &e) || e.ExitCode() != 70 || ran {
		t.Errorf("err = %v, ran %v, want exit 70 and no command", err, ran)
	}
}

// A guest has a host: a missing handle or a service that does not answer is a fault, and the
// command never runs.
func TestSemRunNoServiceRunsNothing(t *testing.T) {
	t.Parallel()
	gone := wiretest.Serve(t, func(net.Conn, wire.Request) {})
	ln, err := (&net.ListenConfig{}).Listen(t.Context(), "unix", gone+".dead")
	if err != nil {
		t.Fatal(err)
	}
	ln.(interface{ SetUnlinkOnClose(bool) }).SetUnlinkOnClose(false)
	_ = ln.Close()
	for sock, want := range map[string]error{filepath.Join(t.TempDir(), "fork.sock"): ErrNoHandle, gone + ".dead": ErrNoService} {
		ran := false
		if _, err := Hold(t.Context(), sock, "itest", nil, func() (int, error) { ran = true; return 0, nil }); !errors.Is(err, want) || ran {
			t.Errorf("%s: err = %v, ran %v, want %v and no command", sock, err, ran, want)
		}
	}
}

// Where the service ends the lease under the command, as a restart does, the client warns once
// and lets the command finish.
func TestSemRunWarnsWhenTheLeaseDrops(t *testing.T) {
	t.Parallel()
	sock := wiretest.Serve(t, func(conn net.Conn, _ wire.Request) {
		_ = wire.WriteFrame(conn, wire.TypeGranted, nil)
	})
	notes := &lines{}
	const warning = "sem: the fork service ended the lease of itest, so the command runs on past its count\n"
	exit, err := Hold(t.Context(), sock, "itest", notes, func() (int, error) {
		for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
			if notes.String() != "" {
				return 0, nil
			}
		}
		return 1, nil
	})
	if exit != 0 || err != nil || notes.String() != warning {
		t.Errorf("exit %d, %v, notes %q, want the warning once", exit, err, notes)
	}
}

func TestSemListPrintsTheTable(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	sems := []wire.Semaphore{
		{Name: "build", Count: 4, Holders: []wire.Holder{}, Waiters: []wire.Holder{}},
		{Name: "itest", Count: 1, Holders: []wire.Holder{{Caller: "ci", Since: now.Add(-12 * time.Minute)}},
			Waiters: []wire.Holder{{Caller: "ci-1", Since: now.Add(-30 * time.Second)}, {Caller: "a\x1bb", Since: now.Add(-50 * time.Hour)}}},
	}
	var out strings.Builder
	if err := PrintSems(&out, sems, now); err != nil {
		t.Fatal(err)
	}
	want := "NAME   COUNT  HOLDERS         WAITERS\n" +
		"build  4      -               -\n" +
		"itest  1      ci (since 12m)  ci-1 (since 30s), a?b (since 2d)\n"
	if out.String() != want {
		t.Errorf("table =\n%s\nwant\n%s", out.String(), want)
	}
}
