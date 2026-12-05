package daemon

import (
	"context"
	"net"
	"slices"
	"testing"
	"time"

	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
)

// semHost is a service whose WS_SEMAPHORES holds itest, a slot of 1, for the guests a and b.
func semHost(t *testing.T) *host {
	h := newHost(t, family(t), "a", "b")
	h.svc.Load = limitsOf(Limits{Running: 2, Total: 4, Depth: 3, Idle: time.Minute, Keep: time.Hour, Semaphores: map[string]int{"itest": 1}})
	h.run(t)
	return h
}

// semRun dials sock and asks for a slot of itest. The test's end closes the connection.
func semRun(t *testing.T, sock string) net.Conn {
	conn, err := net.DialTimeout("unix", sock, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	payload, err := wire.Call(wire.OpSemRun, wire.SemRunRequest{Name: "itest"})
	if err != nil {
		t.Fatal(err)
	}
	if err := wire.WriteFrame(conn, wire.TypeRequest, payload); err != nil {
		t.Fatal(err)
	}
	return conn
}

// next reads the connection's next frame, or fails the test after 5 s.
func next(t *testing.T, conn net.Conn) wire.Frame {
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	f, err := wire.ReadFrame(conn, wire.MaxReply)
	if err != nil {
		t.Fatalf("no frame came: %v", err)
	}
	return f
}

// semList returns the service's semaphores, as sock's caller sees them.
func semList(t *testing.T, sock string) []wire.Semaphore {
	payload, err := wire.Call(wire.OpSemList, nil)
	if err != nil {
		t.Fatal(err)
	}
	frames := call(t, sock, payload)
	var r wire.Reply
	var out wire.SemListReply
	if len(frames) != 1 || wire.Decode(frames[0].Payload, &r) != nil || wire.Decode(r.Data, &out) != nil {
		t.Fatalf("sem.list = %v", frames)
	}
	return out.Semaphores
}

// waitFor reads the list until ok holds of it, for 5 s.
func waitFor(t *testing.T, sock string, ok func([]wire.Semaphore) bool) {
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		if ok(semList(t, sock)) {
			return
		}
	}
	t.Fatalf("the semaphores stay %+v", semList(t, sock))
}

// A slot is held while its connection is open: the second guest waits, with a note, until the
// first one's connection closes.
func TestSemReleasesWhenTheConnectionCloses(t *testing.T) {
	h := semHost(t)
	first := semRun(t, h.sock("a"))
	if f := next(t, first); f.Type != wire.TypeGranted {
		t.Fatalf("a got %v, want granted", f)
	}
	second := semRun(t, h.sock("b"))
	if f := next(t, second); f.Type != wire.TypeNote || string(f.Payload) != "waiting for itest: held by a" {
		t.Fatalf("b got %v %q, want the note of its wait", f.Type, f.Payload)
	}
	// b sees a's name as it waits: the semaphores are the host's.
	got := semList(t, h.sock("b"))
	if len(got) != 1 || !slices.Equal(callers(got[0].Holders), []string{"a"}) || !slices.Equal(callers(got[0].Waiters), []string{"b"}) {
		t.Errorf("b lists %+v", got)
	}
	_ = first.Close()
	if f := next(t, second); f.Type != wire.TypeGranted {
		t.Fatalf("b got %v once a closed, want granted", f)
	}
	_ = second.Close()
	waitFor(t, h.svc.RootSocket, func(s []wire.Semaphore) bool { return len(s[0].Holders) == 0 })
}

// Any frame from a holder past its request ends its lease, as a close does.
func TestSemFrameFromTheHolderEndsTheLease(t *testing.T) {
	h := semHost(t)
	conn := semRun(t, h.sock("a"))
	if f := next(t, conn); f.Type != wire.TypeGranted {
		t.Fatalf("got %v, want granted", f)
	}
	if err := wire.WriteFrame(conn, wire.TypeNote, nil); err != nil {
		t.Fatal(err)
	}
	waitFor(t, h.sock("b"), func(s []wire.Semaphore) bool { return len(s[0].Holders) == 0 })
}

func TestSemUnknownNameFailsOverTheSocket(t *testing.T) {
	h := semHost(t)
	payload, err := wire.Call(wire.OpSemRun, wire.SemRunRequest{Name: "nosuch"})
	if err != nil {
		t.Fatal(err)
	}
	if f := failOf(t, call(t, h.sock("a"), payload)); f.Code != "sem-unknown" || f.Exit != 70 {
		t.Errorf("fail = %+v, want sem-unknown, exit 70", f)
	}
}

// The service's stop ends every connection, so every lease, and a waiter's too.
func TestSemServiceStopReleasesEveryLease(t *testing.T) {
	h := semHost(t)
	holder := semRun(t, h.sock("a"))
	if f := next(t, holder); f.Type != wire.TypeGranted {
		t.Fatalf("a got %v, want granted", f)
	}
	waiter := semRun(t, h.sock("b"))
	if f := next(t, waiter); f.Type != wire.TypeNote {
		t.Fatalf("b got %v, want a note", f)
	}
	h.stop()
	<-h.done
	// The call's last frame may beat the close, so a frame or two may come before the end.
	for _, conn := range []net.Conn{holder, waiter} {
		_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
		var err error
		for range 3 {
			if _, err = wire.ReadFrame(conn, wire.MaxReply); err != nil {
				break
			}
		}
		if err == nil || isTimeout(err) {
			t.Errorf("a connection read %v after the stop, want it closed", err)
		}
	}
	if got := h.svc.sems.List(); len(got[0].Holders)+len(got[0].Waiters) != 0 {
		t.Errorf("the stopped service holds %+v", got)
	}
}

// A reload reads the counts again, for the leases taken after it.
func TestSemReloadReadsTheCounts(t *testing.T) {
	h := semHost(t)
	h.svc.Load = limitsOf(Limits{Running: 2, Total: 4, Depth: 3, Idle: time.Minute, Keep: time.Hour, Semaphores: map[string]int{"itest": 2, "build": 1}})
	if _, err := h.svc.Reload(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	got := semList(t, h.sock("a"))
	if len(got) != 2 || got[0].Name != "build" || got[1].Count != 2 {
		t.Errorf("list = %+v, want build and itest of 2", got)
	}
}
