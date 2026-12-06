package daemon

import (
	"slices"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

const (
	markPush = "run incus file push --uid 0 --gid 0 --mode 0444 - a-2/etc/ws/fork"
	idPush   = "run incus file push --uid 0 --gid 0 --mode 0444 - a-2/etc/machine-id"
	bornSet  = "run incus config set a-2 user.ws.born="
)

// A create leaves the fork's own name in /etc/ws/fork, after the machine-id and before the birth.
func TestCreateLeavesTheMarkBeforeTheBirth(t *testing.T) {
	svc, m, _ := lifecycleHost(t)
	copyResults(t, m)
	if err := svc.Copy(t.Context(), nodeOf(guestA()), forkOf); err != nil {
		t.Fatal(err)
	}
	id, mark, born := called(m.Calls, idPush), called(m.Calls, markPush), called(m.Calls, bornSet)
	if id < 0 || mark < id || born < mark {
		t.Errorf("calls = %q, want the machine-id, the mark, then the birth", m.Calls)
	}
	if len(m.Inputs) != 2 || m.Inputs[1] != "a-2\n" {
		t.Errorf("inputs = %q, want the machine-id and %q", m.Inputs, "a-2\n")
	}
}

// A clone of a fork holds its parent's mark, and the create replaces it by the fork's own name.
func TestTheMarkOfAForksForkIsItsOwnName(t *testing.T) {
	svc, m, _ := lifecycleHost(t)
	m.Results["incus file push --uid 0 --gid 0 --mode 0444 - a-2-1/etc/ws/fork"] = effecttest.Result{}
	f := Fork{Name: "a-2-1", ID: 900008, Parent: "a-2"}
	if err := markPart(svc).Created(t.Context(), f); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(m.Inputs, []string{"a-2-1\n"}) {
		t.Errorf("inputs = %q, want the fork's own name alone", m.Inputs)
	}
	if called(m.Calls, "run incus file push --uid 0 --gid 0 --mode 0444 - a-2-1/etc/ws/fork") < 0 {
		t.Errorf("calls = %q, want the mark pushed to a-2-1", m.Calls)
	}
}
