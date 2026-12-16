package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
)

// A request that names another guest still runs as the listener's caller. List over a's socket
// shows a's forks, whatever the request says, and a field that names a caller is refused.
func TestCallerIsTheListenerNotTheRequest(t *testing.T) {
	t.Parallel()
	h := newHost(t, family(t), "a", "b")
	h.run(t)
	if got := listed(t, h.sock("a")); !slices.Equal(got, []string{"a-1", "a-2", "a-1-1"}) {
		t.Errorf("a lists %v", got)
	}
	if got := listed(t, h.sock("b")); !slices.Equal(got, []string{"b-1"}) {
		t.Errorf("b lists %v", got)
	}
	if got := listed(t, h.svc.RootSocket); len(got) != 4 {
		t.Errorf("root lists %v, want every fork", got)
	}
	for _, forged := range []string{`{"op":"list","caller":"b"}`, `{"op":"list","args":{"caller":"b"}}`, `{"op":"list","args":{"name":"b"}}`} {
		if f := failOf(t, call(t, h.sock("a"), []byte(forged))); f.Code != "bad-request" || f.Exit != wire.ExitUsage {
			t.Errorf("%s = %+v, want bad-request", forged, f)
		}
	}
	// A guest's word that names a name by an operation of a subtree runs as the listener's caller.
	h2 := newHost(t, family(t), "a", "b")
	h2.svc.ops = append(h2.svc.ops, Handle("whoami", OnSubtree, func(a *struct{ Name string }) []*string { return []*string{&a.Name} },
		func(c *Call, a struct{ Name string }) (any, error) { return c.Caller.Name + ">" + a.Name, nil }))
	h2.run(t)
	reply := func(sock, args string) string {
		frames := call(t, sock, []byte(`{"op":"whoami","args":`+args+`}`))
		if len(frames) != 1 || frames[0].Type != wire.TypeReply {
			return string(frames[0].Payload)
		}
		var r wire.Reply
		var s string
		_ = wire.Decode(frames[0].Payload, &r)
		_ = json.Unmarshal(r.Data, &s)
		return s
	}
	if got := reply(h2.sock("a"), `{"Name":"a-1"}`); got != "a>a-1" {
		t.Errorf("a on a-1 = %q", got)
	}
	if got := reply(h2.sock("b"), `{"Name":"a-1"}`); got == "b>a-1" {
		t.Error("b reached a's fork")
	}
}

func TestUnknownOperationFails(t *testing.T) {
	t.Parallel()
	h := newHost(t, family(t), "a")
	h.run(t)
	if f := failOf(t, call(t, h.sock("a"), []byte(`{"op":"launch-missiles"}`))); f.Code != "unknown-op" || f.Exit != wire.ExitUsage {
		t.Errorf("fail = %+v", f)
	}
	if f := failOf(t, call(t, h.sock("a"), []byte(`not json`))); f.Code != "bad-request" {
		t.Errorf("fail = %+v", f)
	}
	// Only the host's root reloads.
	if f := failOf(t, call(t, h.sock("a"), []byte(`{"op":"reload"}`))); f.Code != "root-only" || f.Exit != wire.ExitNoPerm {
		t.Errorf("a guest's reload = %+v", f)
	}
}

// A connection that sends no request within the wait is closed, and one that claims a frame over
// the bound is closed with no answer.
func TestFirstFrameTimesOut(t *testing.T) {
	t.Parallel()
	h := newHost(t, family(t), "a")
	h.svc.FirstFrame = 100 * time.Millisecond
	h.run(t)
	conn, err := net.Dial("unix", h.sock("a"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	start := time.Now()
	if _, err := conn.Read(make([]byte, 1)); err == nil || time.Since(start) > 3*time.Second {
		t.Errorf("read = %v after %v, want the service to close the idle connection", err, time.Since(start))
	}
	long, err := net.Dial("unix", h.sock("a"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = long.Close() }()
	_ = long.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := long.Write([]byte{byte(wire.TypeRequest), 0xff, 0xff, 0xff, 0xff}); err != nil {
		t.Fatal(err)
	}
	if n, err := long.Read(make([]byte, 1)); n != 0 || err == nil {
		t.Errorf("read %d bytes, %v: an oversize frame gets no answer", n, err)
	}
}

// A listener holds PerListener connections, and the service PerService: one past a cap is closed.
func TestConnectionCaps(t *testing.T) {
	t.Parallel()
	h := newHost(t, family(t), "a", "b")
	h.svc.PerListener, h.svc.PerService = 2, 3
	h.run(t)
	open := func(name string) net.Conn {
		c, err := net.Dial("unix", h.sock(name))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = c.Close() })
		return c
	}
	// A close returns the read at once, so a connection expected closed waits long, as a loaded
	// machine delays the service, and one expected open waits short.
	closedByService := func(c net.Conn, wait time.Duration) bool {
		_ = c.SetReadDeadline(time.Now().Add(wait))
		_, err := c.Read(make([]byte, 1))
		return err != nil && !isTimeout(err)
	}
	a1, a2 := open("a"), open("a")
	time.Sleep(100 * time.Millisecond)
	a3 := open("a")
	if !closedByService(a3, 10*time.Second) {
		t.Error("a third connection of a listener of two stays open")
	}
	b1 := open("b")
	time.Sleep(100 * time.Millisecond)
	if closedByService(a1, 200*time.Millisecond) || closedByService(a2, 200*time.Millisecond) || closedByService(b1, 200*time.Millisecond) {
		t.Error("a connection under the caps was closed")
	}
	b2 := open("b")
	if !closedByService(b2, 10*time.Second) {
		t.Error("a fourth connection of a service of three stays open")
	}
	// A slot comes back where a connection closes.
	_ = a1.Close()
	// The service frees the slot as its handler reads the end, which a loaded machine delays.
	payload, err := wire.Call(wire.OpList, nil)
	if err != nil {
		t.Fatal(err)
	}
	// The reply that shows the slot is the one read: a second call could meet the first one's slot.
	// Until then the service closes the connection, which may fail the write.
	var frames []wire.Frame
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if frames, err = tryCall(h.sock("a"), payload); err == nil && len(frames) == 1 && frames[0].Type == wire.TypeReply {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the slot of a closed connection did not come back in 5 s")
		}
	}
	if got := listNames(t, frames); len(got) != 3 {
		t.Errorf("list after a slot freed = %v", got)
	}
}

func isTimeout(err error) bool {
	var ne net.Error
	return errors.As(err, &ne) && ne.Timeout()
}

// Stopping closes each listener and removes its socket, an open connection too.
func TestServeStopsAndRemovesSockets(t *testing.T) {
	t.Parallel()
	h := newHost(t, family(t), "a", "b")
	h.run(t)
	conn, err := net.Dial("unix", h.sock("a"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	h.stop()
	select {
	case <-h.done:
	case <-time.After(5 * time.Second):
		t.Fatal("the service did not stop in 5 s")
	}
	for _, p := range []string{h.sock("a"), h.sock("b"), h.svc.RootSocket} {
		if _, err := os.Lstat(p); err == nil {
			t.Errorf("%s stays after the service stopped", p)
		}
	}
	_ = conn.SetReadDeadline(time.Now().Add(time.Second))
	if _, err := conn.Read(make([]byte, 1)); err == nil || isTimeout(err) {
		t.Errorf("the open connection read %v, want it closed", err)
	}
}

// reload changes the limits for the next call, attaches a guest that came, and names the one whose
// directory is missing. With check it changes nothing.
func TestReloadReadsTheLimitsAndAttachesNewGuests(t *testing.T) {
	t.Parallel()
	h := newHost(t, family(t), "a")
	limits := Limits{Running: 2, Total: 4, Depth: 3, Idle: time.Minute, Keep: time.Hour}
	h.svc.Load = func(context.Context) (Limits, error) { return limits, nil }
	h.run(t)
	reload := func(args string) wire.ReloadReply {
		frames := call(t, h.svc.RootSocket, []byte(`{"op":"reload","args":`+args+`}`))
		if len(frames) != 1 || frames[0].Type != wire.TypeReply {
			t.Fatalf("reload = %v", frames)
		}
		var r wire.Reply
		var out wire.ReloadReply
		if err := wire.Decode(frames[0].Payload, &r); err != nil || wire.Decode(r.Data, &out) != nil {
			t.Fatalf("reply %s", frames[0].Payload)
		}
		return out
	}
	first := reload(`{"check":true}`)
	if !slices.Equal(first.Listeners, []string{"a"}) || !slices.Equal(first.Missing, []string{"a-1", "a-1-1", "a-2", "b", "b-1"}) {
		t.Errorf("check = %+v: it names the instances with no listener", first)
	}
	// b's directory comes, as tmpfiles make it. Forks' are the service's.
	if err := os.Mkdir(h.dir+"/b", 0o750); err != nil {
		t.Fatal(err)
	}
	h.m.Dirs[h.dir+"/b"] = 0o710
	for _, f := range []string{"a-1", "a-1-1", "a-2", "b-1"} {
		if err := os.Mkdir(h.dir+"/"+f, 0o750); err != nil {
			t.Fatal(err)
		}
	}
	limits.Running = 7
	got := reload(`{}`)
	if got.Limits.Running != 7 || got.Limits.IdleSeconds != 60 || got.Limits.KeepSeconds != 3600 {
		t.Errorf("limits = %+v, want the file's again", got.Limits)
	}
	if !slices.Equal(got.Listeners, []string{"a", "a-1", "a-1-1", "a-2", "b", "b-1"}) || len(got.Missing) != 0 {
		t.Errorf("reload = %+v, want a listener each", got)
	}
	if got := listed(t, h.sock("b")); !slices.Equal(got, []string{"b-1"}) {
		t.Errorf("b lists %v after its listener came", got)
	}
}

// An operation that outlasts the write wait still sends its reply: the wait starts at the frame.
func TestReplyAfterALongOperationIsSent(t *testing.T) {
	t.Parallel()
	h := newHost(t, family(t), "a")
	h.svc.WriteWait = 100 * time.Millisecond
	h.svc.ops = append(h.svc.ops, Handle("slow", OnNone, nil, func(*Call, struct{}) (any, error) {
		time.Sleep(300 * time.Millisecond)
		return "done", nil
	}))
	h.run(t)
	if frames := call(t, h.sock("a"), []byte(`{"op":"slow"}`)); len(frames) != 1 || frames[0].Type != wire.TypeReply {
		t.Errorf("frames = %v, want the reply of an operation that took 3 write waits", frames)
	}
}

// The service says ready once its guests listen, as systemd's notify type waits for.
func TestReadyIsCalledOnceTheGuestsListen(t *testing.T) {
	t.Parallel()
	h := newHost(t, family(t), "a")
	ready := make(chan bool, 1)
	h.svc.Ready = func() {
		_, err := os.Lstat(h.sock("a"))
		ready <- err == nil
	}
	h.run(t)
	select {
	case listening := <-ready:
		if !listening {
			t.Error("ready was called before a's socket was made")
		}
	case <-time.After(5 * time.Second):
		t.Error("ready was not called")
	}
}

// A reload that reaches its reconcile after the service stopped attaches nothing, which nothing
// would close.
func TestReloadAfterStopAttachesNothing(t *testing.T) {
	t.Parallel()
	h := newHost(t, family(t), "a")
	h.run(t)
	h.stop()
	<-h.done
	if err := os.Mkdir(h.dir+"/b", 0o750); err != nil {
		t.Fatal(err)
	}
	h.m.Dirs[h.dir+"/b"] = 0o710
	got, err := h.svc.Reload(t.Context(), false)
	if err != nil || len(got.Listeners) != 0 {
		t.Errorf("Reload = %+v, %v, want no listener of a stopped service", got, err)
	}
	if _, err := os.Lstat(h.sock("b")); err == nil {
		t.Error("a stopped service listens for b")
	}
}
