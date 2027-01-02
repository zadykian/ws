package daemon

import (
	"errors"
	"net"
	"testing"
	"time"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
)

// A client that closes its connection ends its call, as a killed fork run ends its create, whose
// undo then removes what it made.
func TestACallEndsWhereItsClientCloses(t *testing.T) {
	t.Parallel()
	h := newHost(t, family(t), "a")
	began, ended := make(chan struct{}), make(chan error, 1)
	h.svc.ops = append(h.svc.ops, Handle("hold", OnNone, nil, func(c *Call, _ struct{}) (any, error) {
		close(began)
		select {
		case <-c.Ctx.Done():
			ended <- c.Ctx.Err()
		case <-time.After(5 * time.Second):
			ended <- nil
		}
		return nil, c.Ctx.Err()
	}))
	h.run(t)
	conn, err := net.Dial("unix", h.sock("a"))
	if err != nil {
		t.Fatal(err)
	}
	if err := wire.WriteFrame(conn, wire.TypeRequest, []byte(`{"op":"hold"}`)); err != nil {
		t.Fatal(err)
	}
	<-began
	_ = conn.Close()
	if err := <-ended; err == nil {
		t.Error("the call ran on after its client closed")
	}
}

// A connection that claims a frame over the bound is closed with no answer, before the first
// frame's wait ends.
func TestOversizeFrameGetsNoAnswer(t *testing.T) {
	t.Parallel()
	h := newHost(t, family(t), "a")
	h.run(t)
	conn, err := net.Dial("unix", h.sock("a"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := conn.Write([]byte{byte(wire.TypeRequest), 0xff, 0xff, 0xff, 0xff}); err != nil {
		t.Fatal(err)
	}
	if n, err := conn.Read(make([]byte, 1)); n != 0 || err == nil || isTimeout(err) {
		t.Errorf("read %d bytes, %v: want the connection closed with no answer", n, err)
	}
}

// The dispatcher reads no tree for an operation that needs none: reload lists the instances once,
// by its own read, and the semaphores answer while Incus's list fails.
func TestACallThatNeedsNoTreeListsNoInstance(t *testing.T) {
	t.Parallel()
	h := semHost(t)
	lists := func() int { return listsOf(h) }
	before := lists()
	payload, err := wire.Call(wire.OpReload, wire.ReloadRequest{Check: true})
	if err != nil {
		t.Fatal(err)
	}
	if frames := call(t, h.svc.RootSocket, payload); len(frames) != 1 || frames[0].Type != wire.TypeReply {
		t.Fatalf("reload = %v", frames)
	}
	if got := lists() - before; got != 1 {
		t.Errorf("reload listed the instances %d times, want once", got)
	}
	h.m.Results[listCommand] = effecttest.Result{Err: errors.New("incus does not answer")}
	if got := semList(t, h.sock("a")); len(got) != 1 {
		t.Errorf("sem.list = %+v, want itest", got)
	}
	if f := next(t, semRun(t, h.sock("a"))); f.Type != wire.TypeGranted {
		t.Errorf("sem.run got %v, want granted", f.Type)
	}
}

// listsOf counts the lists of the instances that the host's machine ran.
func listsOf(h *host) int {
	n := 0
	for _, c := range h.m.Calls {
		if c == "run "+listCommand {
			n++
		}
	}
	return n
}

// Create and reload read their own trees, so the dispatcher lists none for them: a refused create
// lists no instance, and a reload's check lists them once.
func TestCreateAndReloadListOnlyTheirOwn(t *testing.T) {
	t.Parallel()
	h := newHost(t, family(t), "a")
	h.svc.Load = limitsOf(Limits{Running: 2, Total: 4, Depth: 3, Idle: time.Minute})
	h.run(t)
	before := listsOf(h)
	payload, err := wire.Call(wire.OpCreate, wire.CreateRequest{Label: "a-1"})
	if err != nil {
		t.Fatal(err)
	}
	if f := failOf(t, call(t, h.sock("a"), payload)); f.Code != "bad-request" {
		t.Fatalf("create = %+v, want bad-request", f)
	}
	if got := listsOf(h) - before; got != 0 {
		t.Errorf("a refused create listed the instances %d times, want none", got)
	}
	before = listsOf(h)
	if payload, err = wire.Call(wire.OpReload, wire.ReloadRequest{Check: true}); err != nil {
		t.Fatal(err)
	}
	if frames := call(t, h.svc.RootSocket, payload); len(frames) != 1 || frames[0].Type != wire.TypeReply {
		t.Fatalf("reload = %v", frames)
	}
	if got := listsOf(h) - before; got != 1 {
		t.Errorf("a reload's check listed the instances %d times, want once", got)
	}
}

// An operation's bound covers the dispatcher's read of the tree, as the read waits its turn behind
// a list that may hang.
func TestABoundCoversTheTreesRead(t *testing.T) {
	t.Parallel()
	h := newHost(t, family(t), "a")
	op := Handle("bounded", OnNone, nil, func(*Call, struct{}) (any, error) { return struct{}{}, nil })
	op.Within = 50 * time.Millisecond
	h.svc.ops = append(h.svc.ops, op)
	h.run(t)
	h.svc.reader.mu.Lock()
	if h.svc.reader.turn == nil {
		h.svc.reader.turn = make(chan struct{}, 1)
	}
	turn := h.svc.reader.turn
	h.svc.reader.mu.Unlock()
	turn <- struct{}{}
	t.Cleanup(func() { <-turn })
	conn, err := net.Dial("unix", h.sock("a"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	_ = conn.SetDeadline(time.Now().Add(2 * time.Second))
	if err := wire.WriteFrame(conn, wire.TypeRequest, []byte(`{"op":"bounded"}`)); err != nil {
		t.Fatal(err)
	}
	if f, err := wire.ReadFrame(conn, wire.MaxReply); err != nil || f.Type != wire.TypeFail {
		t.Errorf("a call whose tree waits past its bound got %v, %v, want a fail within its bound", f.Type, err)
	}
}
