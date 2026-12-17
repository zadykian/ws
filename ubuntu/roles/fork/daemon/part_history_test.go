package daemon

import (
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/handles"
)

// Each fork takes the history volume of its listed guest, at any depth, so one database holds the
// tree's history.
func TestForkTakesItsRootsHistoryVolume(t *testing.T) {
	t.Parallel()
	tree := []Instance{guestA(), forkOfA("a-1", "a", "900003"), forkOfA("a-3", "a-1", "900005")}
	for parent, depth := range map[string]int{"a": 1, "a-1": 2, "a-3": 3} {
		svc, m, _ := lifecycleHost(t)
		m.Results[listCommand] = effecttest.Result{Out: instanceList(t, tree...)}
		node, _ := NewTree(tree).Node(parent)
		plan := &CopyPlan{Parent: node, Config: map[string]string{}, Devices: map[string]map[string]string{}}
		if err := historyPart(svc).Copy(t.Context(), plan, forkOf); err != nil {
			t.Fatalf("depth %d: %v", depth, err)
		}
		if got := plan.Devices[handles.HistoryDevice]["source"]; got != "a-history" {
			t.Errorf("depth %d: the fork's history source = %q, want a-history", depth, got)
		}
	}
}

// The copy names the root's history volume on Incus's command line.
func TestCreateCopiesWithTheRootsHistoryVolume(t *testing.T) {
	t.Parallel()
	svc, m, _ := lifecycleHost(t)
	copyResults(t, m)
	if err := svc.Copy(t.Context(), nodeOf(guestA()), forkOf); err != nil {
		t.Fatal(err)
	}
	if len(m.copies) != 1 || !slices.Contains(m.copies[0], "history,source=a-history") {
		t.Errorf("copies = %q, want one that sets history's source to a-history", m.copies)
	}
}

// A guest that holds no history device fails the create before it makes any volume or copy.
func TestCreateFailsWhereTheRootHasNoHistoryVolume(t *testing.T) {
	t.Parallel()
	svc, m, _ := lifecycleHost(t)
	copyResults(t, m)
	a := guestA()
	delete(a.Devices, handles.HistoryDevice)
	m.Results[listCommand] = effecttest.Result{Out: instanceList(t, a)}
	err := svc.Copy(t.Context(), nodeOf(a), forkOf)
	if err == nil || !strings.Contains(err.Error(), "the guest a holds no device history: run ws ubuntu host setup") {
		t.Fatalf("err = %v, want the guest, its missing device and the setup named", err)
	}
	if len(m.copies) != 0 || called(m.Calls, "run incus storage volume create") >= 0 {
		t.Errorf("copies %q, calls %q: the create made something", m.copies, m.Calls)
	}
}

// A fork cut before the volume holds no history device, so a cut from it names the fix: Incus
// would refuse a device that the copied parent lacks.
func TestCutFailsFromAForkWithNoHistoryDevice(t *testing.T) {
	t.Parallel()
	svc, m, _ := lifecycleHost(t)
	old := forkOfA("a-1", "a", "900003")
	delete(old.Devices, handles.HistoryDevice)
	m.Results[listCommand] = effecttest.Result{Out: instanceList(t, guestA(), old)}
	node, _ := NewTree([]Instance{guestA(), old}).Node("a-1")
	plan := &CopyPlan{Parent: node, Config: map[string]string{}, Devices: map[string]map[string]string{}}
	err := historyPart(svc).Copy(t.Context(), plan, forkOf)
	want := "the fork a-1 predates the history volume: cut from a, or remove the fork and cut it again"
	if err == nil || err.Error() != want {
		t.Fatalf("err = %v, want %q", err, want)
	}
	if _, set := plan.Devices[handles.HistoryDevice]; set {
		t.Errorf("devices = %v: the refused cut still names the volume", plan.Devices)
	}
}

// A fork's removal leaves the guest's history volume, which every fork of its tree mounts.
func TestForkRemovalKeepsTheHistoryVolume(t *testing.T) {
	t.Parallel()
	svc, m, _ := lifecycleHost(t)
	copyResults(t, m)
	fork := forkOfA("a-2", "a", "900007")
	m.Results[listCommand] = effecttest.Result{Out: instanceList(t, guestA(), fork)}
	m.Results["incus storage volume list ws type=custom --format csv --columns n"] = effecttest.Result{Out: []byte("a-claude\na-docker\na-history\na-2-docker\n")}
	if err := svc.Remove(t.Context(), forkOf, false); err != nil {
		t.Fatal(err)
	}
	if called(m.Calls, "run incus storage volume delete ws a-2-docker") < 0 {
		t.Fatalf("calls %q: the fork's Docker volume stays", m.Calls)
	}
	for _, c := range m.Calls {
		if strings.Contains(c, "volume delete") && strings.Contains(c, "history") {
			t.Errorf("call %q deletes a history volume", c)
		}
	}
}
