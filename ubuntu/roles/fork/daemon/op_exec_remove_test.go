package daemon

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
	incusrole "github.com/zadykian/ws/ubuntu/roles/incus"
)

// removing is a part whose Removing hook says that a removal began.
func removing(began chan<- string) []Part {
	return []Part{{Name: "probe", Removing: func(_ context.Context, f Fork) error {
		began <- f.Name
		return nil
	}}}
}

// startExec dials a's socket and sends an exec of the request, whose connection the test closes.
func startExec(t *testing.T, h *host, req wire.ExecRequest) net.Conn {
	conn, err := net.Dial("unix", h.sock("a"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	payload, _ := wire.Call(wire.OpExec, req)
	if err := wire.WriteFrame(conn, wire.TypeRequest, payload); err != nil {
		t.Fatal(err)
	}
	return conn
}

// A restart of the service ends the stream of fork run --rm, and the fork stays, as every fork does.
func TestExecWithRemoveKeepsTheForkAtARestart(t *testing.T) {
	h, s := execHost(t, 8, func(ctx context.Context, _ []string, _ effect.StreamSpec) (int, error) {
		<-ctx.Done()
		return -1, ctx.Err()
	})
	began := make(chan string, 1)
	h.svc.Parts = removing(began)
	h.m.Results["incus stop a-1-1"] = effecttest.Result{}
	startExec(t, h, wire.ExecRequest{Name: "a-1-1", Remove: true})
	<-s.execs
	h.stop()
	<-h.done
	select {
	case name := <-began:
		t.Errorf("the service's stop removed %s", name)
	default:
	}
}

// A client that closes while its fork starts leaves no fork of fork run --rm running.
func TestExecWithRemoveRemovesAForkItStartedForAClientGone(t *testing.T) {
	h, _ := execHost(t, 8, nil)
	booted, closed := make(chan struct{}), make(chan struct{})
	began := make(chan string, 1)
	h.svc.Parts = []Part{removing(began)[0], {Name: "boot", Started: func(context.Context, Fork) error {
		close(booted)
		<-closed
		return nil
	}}}
	h.m.Results["incus start a-2"] = effecttest.Result{}
	h.m.Results["incus exec a-2 -- sh -c "+incusrole.ReadyScript] = effecttest.Result{}
	h.m.Results["incus delete --force a-2"] = effecttest.Result{}
	h.m.Results["rm -rf -- "+h.dir+"/a-2"] = effecttest.Result{}
	conn := startExec(t, h, wire.ExecRequest{Name: "a-2", Argv: []string{"true"}, Remove: true})
	<-booted
	_ = conn.Close()
	close(closed)
	select {
	case name := <-began:
		if name != "a-2" {
			t.Errorf("removed %s", name)
		}
	case <-time.After(5 * time.Second):
		t.Error("a-2 stayed after its client closed during its start")
	}
}

// The removal holds the fork's creates back from its count of the fork's forks to its end. So no
// fork is made of a fork on its way out.
func TestExecRemovalHoldsTheForksCreates(t *testing.T) {
	h, _ := execHost(t, 8, func(context.Context, []string, effect.StreamSpec) (int, error) { return 0, nil })
	began := make(chan string, 1)
	h.svc.Parts = removing(began)
	h.m.Results["incus stop a-1-1"] = effecttest.Result{}
	unlock := h.svc.creating.parents.Lock("a-1-1")
	startExec(t, h, wire.ExecRequest{Name: "a-1-1", Remove: true})
	select {
	case <-began:
		t.Error("the removal began while a create of the fork held its lock")
	case <-time.After(300 * time.Millisecond):
	}
	unlock()
	select {
	case <-began:
	case <-time.After(5 * time.Second):
		t.Error("the removal did not begin once the lock was free")
	}
}

// The removal holds the fork's start lock and marks it, as fork remove does. So another exec's
// start of the fork waits for its end, and a create neither copies it nor counts it meanwhile.
func TestExecRemovalHoldsTheForksStarts(t *testing.T) {
	h, _ := execHost(t, 8, func(context.Context, []string, effect.StreamSpec) (int, error) { return 0, nil })
	began, release := make(chan string, 1), make(chan struct{})
	h.svc.Parts = []Part{{Name: "probe", Removing: func(_ context.Context, f Fork) error {
		began <- f.Name
		<-release
		return nil
	}}}
	h.m.Results["incus stop a-1-1"] = effecttest.Result{}
	startExec(t, h, wire.ExecRequest{Name: "a-1-1", Remove: true})
	<-began
	if removing, _ := h.svc.creating.held(); !removing["a-1-1"] {
		t.Error("the removal of a-1-1 did not mark it")
	}
	var readyErr error
	readied := make(chan struct{})
	go func() {
		defer close(readied)
		readyErr = h.svc.ready(&Call{Ctx: t.Context(), Note: func(string) {}}, "a-1-1", "")
	}()
	select {
	case <-readied:
		t.Errorf("an exec's start of a-1-1 ended during its removal: %v", readyErr)
	case <-time.After(300 * time.Millisecond):
	}
	close(release)
	select {
	case <-readied:
	case <-time.After(5 * time.Second):
		t.Error("the exec's start did not end once the removal had")
	}
}
