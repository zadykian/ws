package daemon

import (
	"context"
	"testing"
	"time"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
)

// count is the number of names that a caller holds or waits on.
func (k *keyedLock) count() int {
	k.mu.Lock()
	defer k.mu.Unlock()
	return len(k.names)
}

// A name's lock keeps a second caller of it waiting until the first unlocks, and no caller of
// another name.
func TestKeyedLockHoldsANameApart(t *testing.T) {
	var k keyedLock
	unlock := k.Lock("a-1")
	took := make(chan func())
	go func() { took <- k.Lock("a-1") }()
	select {
	case <-took:
		t.Fatal("a second caller took a-1's lock while the first held it")
	case <-time.After(100 * time.Millisecond):
	}
	k.Lock("a-2")()
	unlock()
	select {
	case second := <-took:
		second()
	case <-time.After(5 * time.Second):
		t.Fatal("the second caller did not take a-1's lock once it was free")
	}
	if n := k.count(); n != 0 {
		t.Errorf("%d names stay once each caller unlocked", n)
	}
}

// A fork's start lock and its creates' lock go once the fork's exec and its removal end. So the
// service keeps no lock of a fork that went.
func TestExecWithRemoveLeavesNoLock(t *testing.T) {
	h, _ := execHost(t, 8, func(context.Context, []string, effect.StreamSpec) (int, error) { return 0, nil })
	h.svc.Parts = nil
	h.m.Results["incus stop a-1-1"] = effecttest.Result{}
	h.m.Results["incus delete --force a-1-1"] = effecttest.Result{}
	h.m.Results["rm -rf -- "+h.dir+"/a-1-1"] = effecttest.Result{}
	frames := execCall(t, h.sock("a"), wire.ExecRequest{Name: "a-1-1", Argv: []string{"true"}, Remove: true})
	if exitOf(t, frames) != 0 || called(h.m.Calls, "run incus delete --force a-1-1") < 0 {
		t.Fatalf("frames %q, calls %q, want a-1-1 removed", frames, h.m.Calls)
	}
	if starts, creates := h.svc.execs.locks.count(), h.svc.creating.parents.count(); starts != 0 || creates != 0 {
		t.Errorf("%d start locks and %d creates' locks stay", starts, creates)
	}
}
