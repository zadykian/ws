package daemon

import (
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/handles"
)

// The birth is the create's last write, after every Created hook, so that a fork with none is a
// create that stopped halfway.
func TestCopyWritesTheBirthLast(t *testing.T) {
	svc, m, _ := lifecycleHost(t)
	copyResults(t, m)
	if err := svc.Copy(t.Context(), nodeOf(guestA()), forkOf); err != nil {
		t.Fatal(err)
	}
	born := called(m.Calls, "run incus config set a-2 user.ws.born=2026-12-05T10:00:00Z")
	if born < 0 || born < called(m.Calls, "run incus file push") || born < called(m.Calls, "run incus storage volume set") {
		t.Errorf("calls = %q, want the birth written after the Created hooks", m.Calls)
	}
}

// At its start the service removes a fork with no birth, which a stop or a crash left halfway, and
// keeps one whose create ended.
func TestStartRemovesAForkWhoseCreateStoppedHalfway(t *testing.T) {
	svc, m, _ := lifecycleHost(t)
	copyResults(t, m)
	whole := Instance{Name: "a-1", Status: "Stopped", Profiles: []string{handles.ForkProfile},
		Config: map[string]string{KeyID: "900003", KeyParent: "a", KeyBorn: "2026-12-04T10:00:00Z"}}
	half := Instance{Name: "a-2", Status: "Stopped", Profiles: []string{handles.ForkProfile}, Config: map[string]string{KeyID: "900007", KeyParent: "a"}}
	m.Results[listCommand] = effecttest.Result{Out: instanceList(t, guestA(), whole, half)}
	m.After = map[string]map[string]effecttest.Result{"incus delete --force a-2": {listCommand: {Out: instanceList(t, guestA(), whole)}}}
	tree, err := svc.mend(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if _, kept := tree.Node("a-2"); kept || called(m.Calls, "run incus delete --force a-2") < 0 || called(m.Calls, "run incus delete --force a-1") >= 0 {
		t.Errorf("calls = %q, want a-2 removed, and a-1 kept in Incus and the tree", m.Calls)
	}
}

// A fork takes the highest free id, and a guest the lowest. A host's run that read the instances
// before a copy so gives its new guest another id.
func TestForksTakeTheHighestFreeID(t *testing.T) {
	tree := treeOf(t, family(t))
	if got := freeID(tree, nil); got != handles.IDTop-1 {
		t.Errorf("freeID = %d, want %d", got, handles.IDTop-1)
	}
	if got := freeID(tree, map[int]bool{handles.IDTop - 1: true}); got != handles.IDTop-2 {
		t.Errorf("freeID past a taken id = %d, want %d", got, handles.IDTop-2)
	}
}
