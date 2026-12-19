package daemon

import (
	"encoding/json"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// listedStopping is i as incusd lists an instance whose stop is under way: its name and the status
// Error alone. Its query answers with i less its state and snapshots, which that query leaves out.
func listedStopping(t *testing.T, m *copying, i Instance) Instance {
	t.Helper()
	i.State.PID, i.Snapshots = 0, nil
	one, err := json.Marshal(i)
	if err != nil {
		t.Fatal(err)
	}
	m.Results["incus query /1.0/instances/"+i.Name] = effecttest.Result{Out: one}
	return Instance{Name: i.Name, Status: "Error"}
}

// A create beside a fork's stop keeps clear of that fork's id, which the list leaves out while the
// stop runs. So the copy's guard finds the new fork's id held by it alone.
func TestACreateBesideAStopTakesAnotherID(t *testing.T) {
	t.Parallel()
	a1 := forkNode("a-1", "a", "Stopped", 999999, 1, "s27")
	a2, a3 := forkNode("a-2", "a", "Running", 999998, 2, ""), forkNode("a-3", "a", "Running", 999997, 3, "")
	svc, m := createHost(t, roomy, guestA())
	m.Results[listCommand] = effecttest.Result{Out: instanceList(t, guestA(), listedStopping(t, m, a1), a2, a3)}
	m.after = instanceList(t, guestA(), a1, a2, a3, forkNode("a-4", "a", "Stopped", 999996, 4, ""))
	r, err := svc.Create(t.Context(), "a", "i3", "")
	if err != nil || !r.New || r.Fork.Name != "a-4" || len(m.copies) != 1 {
		t.Errorf("Create = %+v, %v, copies %q, want a-4 made by one copy", r, err, m.copies)
	}
}

// A label that a stopping fork holds returns that fork, as it does once the stop is over.
func TestALabelOfAStoppingForkReturnsIt(t *testing.T) {
	t.Parallel()
	svc, m := createHost(t, roomy, guestA())
	a1 := listedStopping(t, m, forkNode("a-1", "a", "Stopped", 999999, 1, "s27"))
	m.Results[listCommand] = effecttest.Result{Out: instanceList(t, guestA(), a1, forkNode("a-2", "a", "Running", 999998, 2, ""))}
	r, err := svc.Create(t.Context(), "a", "s27", "")
	if err != nil || r.New || r.Fork.Name != "a-1" || len(m.copies) != 0 {
		t.Errorf("Create = %+v, %v, copies %q, want a-1 and no copy", r, err, m.copies)
	}
}
