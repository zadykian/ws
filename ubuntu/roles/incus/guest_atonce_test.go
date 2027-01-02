package incus

import (
	"slices"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/ubuntu/values"
)

// Each guest has a chain of its own, in the list's order, after the directories and the image that
// other, which Incus lacks, launches from. What its setup prints starts with its name.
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
	if _, ok := steps[2].(Image); !ok {
		t.Errorf("steps[2] = %T, want the image", steps[2])
	}
	chains, _ := steps[3].(resource.AtOnce)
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

// The image is for a launch alone: a host whose guests all stand imports none, though Incus lacks the
// pinned one. An instance of another profile stands too, as its chain refuses it.
func TestGuestsImportTheImageOnlyWhereOneIsMissing(t *testing.T) {
	t.Parallel()
	both := labAndOther(t)
	for _, tc := range []struct {
		name   string
		held   string
		guests []values.Guest
		want   bool
	}{
		{"all stand", heldLab(), both[:1], false},
		{"none listed", heldLab(), nil, false},
		{"another profile's instance holds the name", heldGuest, both, false},
		{"one is missing", heldLab(), both, true},
	} {
		m := effecttest.NewMachine()
		m.Results["dpkg --print-architecture"] = effecttest.Result{Out: []byte("amd64\n")}
		m.Results[guestList] = effecttest.Result{Out: []byte(tc.held)}
		steps, err := Guests(t.Context(), m, tc.guests, release, &effecttest.Out{})
		if err != nil {
			t.Errorf("%s: err = %v", tc.name, err)
			continue
		}
		if got := slices.ContainsFunc(steps, func(r resource.Resource) bool { _, ok := r.(Image); return ok }); got != tc.want {
			t.Errorf("%s: an import among the steps = %t, want %t", tc.name, got, tc.want)
		}
	}
}
