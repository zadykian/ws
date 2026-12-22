package daemon

import (
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/handles"
	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
)

// The birth is the create's last write, after every Created hook, so that a fork with none is a
// create that stopped halfway.
func TestCopyWritesTheBirthLast(t *testing.T) {
	t.Parallel()
	svc, m, _ := lifecycleHost(t)
	copyResults(t, m)
	if err := svc.Copy(t.Context(), nodeOf(guestA()), nodeOf(guestA()), forkOf); err != nil {
		t.Fatal(err)
	}
	born := called(m.Calls, "run incus config set a-2 user.ws.born=2026-12-05T10:00:00Z")
	if born < 0 || born != len(m.Calls)-1 {
		t.Errorf("calls = %q, want the birth written last", m.Calls)
	}
	for _, hook := range []string{"run incus file push", "run incus storage volume set", "run incus config device set a-2 root size="} {
		if called(m.Calls, hook) < 0 {
			t.Errorf("calls = %q, want the Created write %q", m.Calls, hook)
		}
	}
}

// At its start the service removes a fork with no birth, which a stop or a crash left halfway, and
// keeps one whose create ended.
func TestStartRemovesAForkWhoseCreateStoppedHalfway(t *testing.T) {
	t.Parallel()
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
	t.Parallel()
	tree := treeOf(t, family(t))
	if got := freeID(tree, nil); got != handles.IDTop-1 {
		t.Errorf("freeID = %d, want %d", got, handles.IDTop-1)
	}
	if got := freeID(tree, map[int]bool{handles.IDTop - 1: true}); got != handles.IDTop-2 {
		t.Errorf("freeID past a taken id = %d, want %d", got, handles.IDTop-2)
	}
}

// A fork's Docker volume whose fork has no instance, which a create cut before its instance left,
// is deleted at the start. A guest's volume and a fork's with its instance stay.
func TestStartDeletesTheDockerVolumeOfAForkWithNoInstance(t *testing.T) {
	t.Parallel()
	svc, m, _ := lifecycleHost(t)
	copyResults(t, m)
	whole := Instance{Name: "a-1", Status: "Stopped", Profiles: []string{handles.ForkProfile},
		Config: map[string]string{KeyID: "900003", KeyParent: "a", KeyBorn: "2026-12-04T10:00:00Z"}}
	m.Results[listCommand] = effecttest.Result{Out: instanceList(t, guestA(), whole)}
	m.Results["incus storage volume list ws type=custom --format csv --columns n"] = effecttest.Result{Out: []byte("a-docker\na-1-docker\na-3-docker\n")}
	m.Results["incus storage volume delete ws a-3-docker"] = effecttest.Result{}
	if _, err := svc.mend(t.Context()); err != nil {
		t.Fatal(err)
	}
	if called(m.Calls, "run incus storage volume delete ws a-3-docker") < 0 ||
		called(m.Calls, "run incus storage volume delete ws a-docker") >= 0 || called(m.Calls, "run incus storage volume delete ws a-1-docker") >= 0 {
		t.Errorf("calls = %q, want a-3-docker alone deleted", m.Calls)
	}
}

// The sweep lists the volumes once for all its deletes, as it deletes only those it listed.
func TestSweepListsTheVolumesOnce(t *testing.T) {
	t.Parallel()
	svc, m, _ := lifecycleHost(t)
	m.Results["incus storage volume list ws type=custom --format csv --columns n"] = effecttest.Result{Out: []byte("a-docker\na-1-docker\na-2-docker\n")}
	for _, vol := range []string{"a-1-docker", "a-2-docker"} {
		m.Results["incus storage volume delete ws "+vol] = effecttest.Result{}
	}
	svc.sweepVolumes(t.Context(), treeOf(t, instanceList(t, guestA())))
	lists := 0
	for _, c := range m.Calls {
		if strings.HasPrefix(c, "run incus storage volume list") {
			lists++
		}
	}
	if lists != 1 || called(m.Calls, "run incus storage volume delete ws a-2-docker") < 0 {
		t.Errorf("calls = %q, want one list and both volumes deleted", m.Calls)
	}
}

// unborn is the fork as Incus lists it once a create of it stopped halfway, before its birth.
func unborn(name, parent string, id int, label string) Instance {
	i := forkNode(name, parent, "Stopped", id, 1, label)
	delete(i.Config, KeyBorn)
	return i
}

// A fork whose create stopped halfway, as its undo failed, keeps its label but hands it to no
// create: its parts' Created hooks may not have run.
func TestCreateRefusesALabelThatAHalfMadeForkHolds(t *testing.T) {
	t.Parallel()
	svc, m := createHost(t, roomy, guestA(), unborn("a-1", "a", 900002, "fix"))
	r, err := svc.Create(t.Context(), "a", "fix", "/src")
	if f := failIn(err); f.Code != "halfway" || f.Exit != wire.ExitSoftware || !strings.Contains(f.Message, "remove it") || len(m.copies) != 0 {
		t.Errorf("Create = %+v, %v, copies %q, want a-1 refused as made halfway", r, err, m.copies)
	}
}

// A start, as an exec's, refuses a fork whose create stopped halfway, and one whose create is in
// flight is busy for now.
func TestStartRefusesAForkWithNoBirth(t *testing.T) {
	t.Parallel()
	svc, m := createHost(t, roomy, guestA(), unborn("a-1", "a", 900002, ""))
	if _, err := svc.StartFork(t.Context(), func(string) {}, "a-1"); failIn(err).Code != "halfway" {
		t.Errorf("StartFork of a half-made a-1 = %v, want halfway", err)
	}
	svc.inFlight.named(900002, "a-1")
	if _, err := svc.StartFork(t.Context(), func(string) {}, "a-1"); failIn(err).Code != "busy" || failIn(err).Exit != wire.ExitTempFail {
		t.Errorf("StartFork of a-1 in flight = %v, want busy", err)
	}
	if called(m.Calls, "run incus start") >= 0 {
		t.Errorf("calls = %q, want no start", m.Calls)
	}
}
