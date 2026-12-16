package daemon

import (
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/handles"
)

// forkOfA is the fork name of a, with its devices as a copy of a leaves them.
func forkOfA(name, parent, id string) Instance {
	return Instance{Name: name, Status: "Stopped", Profiles: []string{handles.ForkProfile},
		Config:  map[string]string{KeyID: id, KeyParent: parent},
		Devices: devices("a", "/run/ws/guests/"+name, 900003, "")}
}

// Each fork takes the claude volume of its listed guest, at any depth.
func TestForkTakesItsRootsClaudeVolume(t *testing.T) {
	t.Parallel()
	for parent, depth := range map[string]int{"a": 1, "a-1": 2} {
		svc, m, _ := lifecycleHost(t)
		m.Results[listCommand] = effecttest.Result{Out: instanceList(t, guestA(), forkOfA("a-1", "a", "900003"))}
		a1, _ := NewTree([]Instance{guestA(), forkOfA("a-1", "a", "900003")}).Node(parent)
		plan := &CopyPlan{Parent: a1, Config: map[string]string{}, Devices: map[string]map[string]string{}}
		if err := claudePart(svc).Copy(t.Context(), plan, forkOf); err != nil {
			t.Fatalf("depth %d: %v", depth, err)
		}
		if got := plan.Devices[handles.ClaudeDevice]["source"]; got != "a-claude" {
			t.Errorf("depth %d: the fork's claude source = %q, want a-claude", depth, got)
		}
	}
}

// A guest that holds no claude device fails the create before it makes any volume or copy.
func TestCreateFailsWhereTheRootHasNoClaudeVolume(t *testing.T) {
	t.Parallel()
	svc, m, _ := lifecycleHost(t)
	copyResults(t, m)
	a := guestA()
	delete(a.Devices, handles.ClaudeDevice)
	m.Results[listCommand] = effecttest.Result{Out: instanceList(t, a)}
	err := svc.Copy(t.Context(), nodeOf(a), forkOf)
	if err == nil || !strings.Contains(err.Error(), "the guest a holds no device claude") {
		t.Fatalf("err = %v, want the guest and its missing device named", err)
	}
	if len(m.copies) != 0 || called(m.Calls, "run incus storage volume create") >= 0 {
		t.Errorf("copies %q, calls %q: the create made something", m.copies, m.Calls)
	}
}

// A fork's removal leaves the guest's claude volume, which every fork of its tree mounts.
func TestForkRemovalKeepsTheClaudeVolume(t *testing.T) {
	t.Parallel()
	svc, m, _ := lifecycleHost(t)
	copyResults(t, m)
	fork := forkOfA("a-2", "a", "900007")
	m.Results[listCommand] = effecttest.Result{Out: instanceList(t, guestA(), fork)}
	m.Results["incus storage volume list ws type=custom --format csv --columns n"] = effecttest.Result{Out: []byte("a-claude\na-docker\na-2-docker\n")}
	if err := svc.Remove(t.Context(), forkOf, false); err != nil {
		t.Fatal(err)
	}
	if called(m.Calls, "run incus storage volume delete ws a-2-docker") < 0 {
		t.Fatalf("calls %q: the fork's Docker volume stays", m.Calls)
	}
	for _, c := range m.Calls {
		if strings.Contains(c, "volume delete") && strings.Contains(c, "claude") {
			t.Errorf("call %q deletes a claude volume", c)
		}
	}
}
