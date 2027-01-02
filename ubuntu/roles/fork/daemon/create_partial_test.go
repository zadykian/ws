package daemon

import (
	"encoding/json"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// listedInPart is i as incusd lists an instance that it cannot render: its name and the status
// Error alone. Its query answers with i.
func listedInPart(t *testing.T, m *copying, i Instance) Instance {
	t.Helper()
	one, err := json.Marshal(i)
	if err != nil {
		t.Fatal(err)
	}
	m.Results["incus query /1.0/instances/"+i.Name] = effecttest.Result{Out: one}
	return Instance{Name: i.Name, Status: "Error"}
}

// A create keeps clear of the id of a fork that the list gives in part, with no id. So the
// copy's guard finds the new fork's id held by it alone.
func TestACreateBesideAForkListedInPartTakesAnotherID(t *testing.T) {
	t.Parallel()
	a1 := forkNode("a-1", "a", "Stopped", 999999, 1, "s27")
	a2, a3 := forkNode("a-2", "a", "Running", 999998, 2, ""), forkNode("a-3", "a", "Running", 999997, 3, "")
	svc, m := createHost(t, roomy, guestA())
	m.Results[listCommand] = effecttest.Result{Out: instanceList(t, guestA(), listedInPart(t, m, a1), a2, a3)}
	m.after = instanceList(t, guestA(), a1, a2, a3, forkNode("a-4", "a", "Stopped", 999996, 4, ""))
	r, err := svc.Create(t.Context(), "a", "i3", "")
	if err != nil || !r.New || r.Fork.Name != "a-4" || len(m.copies) != 1 {
		t.Errorf("Create = %+v, %v, copies %q, want a-4 made by one copy", r, err, m.copies)
	}
}

// A label of a fork that the list gives in part returns that fork.
func TestALabelOfAForkListedInPartReturnsIt(t *testing.T) {
	t.Parallel()
	svc, m := createHost(t, roomy, guestA())
	a1 := listedInPart(t, m, forkNode("a-1", "a", "Stopped", 999999, 1, "s27"))
	m.Results[listCommand] = effecttest.Result{Out: instanceList(t, guestA(), a1, forkNode("a-2", "a", "Running", 999998, 2, ""))}
	r, err := svc.Create(t.Context(), "a", "s27", "")
	if err != nil || r.New || r.Fork.Name != "a-1" || len(m.copies) != 0 {
		t.Errorf("Create = %+v, %v, copies %q, want a-1 and no copy", r, err, m.copies)
	}
}
