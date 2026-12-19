package incus

import (
	"slices"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/ubuntu/roles/incus/object"
)

// Each guest has a chain of its own, in the list's order, between the directories and the bridge's
// ACLs. What its setup prints starts with its name.
func TestGuestsSetEachGuestUpInAChainOfItsOwn(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Results["dpkg --print-architecture"] = effecttest.Result{Out: []byte("amd64\n")}
	m.Results[guestList] = effecttest.Result{Out: []byte(heldLab())}
	m.Results[volumeList] = effecttest.Result{Out: []byte("[]")}
	out := &effecttest.Out{}
	steps, err := Guests(t.Context(), m, labAndOther(t), release, out)
	if err != nil || len(steps) != 4 {
		t.Fatalf("steps = %d, err = %v; want four", len(steps), err)
	}
	if _, ok := steps[1].(Dirs); !ok {
		t.Errorf("steps[1] = %T, want the directories", steps[1])
	}
	if acls, ok := steps[3].(object.Object); !ok || acls.Kind.Noun != "network" {
		t.Errorf("steps[3] = %#v, want the bridge's ACLs off", steps[3])
	}
	chains, _ := steps[2].(resource.AtOnce)
	var names []string
	for _, c := range chains {
		names = append(names, c.Name)
		setup, ok := c.Parts[len(c.Parts)-1].(Setup)
		if !ok || setup.Name != c.Name {
			t.Errorf("%s's last part = %#v, want its setup", c.Name, c.Parts[len(c.Parts)-1])
			continue
		}
		setup.Out.Raw("a line of %s", c.Name)
		if want := "raw: " + c.Name + ": a line of " + c.Name; !slices.Contains(out.Lines, want) {
			t.Errorf("lines %q lack %q", out.Lines, want)
		}
	}
	if !slices.Equal(names, []string{"lab", "other"}) {
		t.Errorf("chains = %q, want lab, then other", names)
	}
}
