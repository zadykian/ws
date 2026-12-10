package incus

import (
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/roles/incus/object"
	"github.com/zadykian/ws/ubuntu/values"
)

func TestClaudeVolumeIsMadeBeforeItsGuest(t *testing.T) {
	m := effecttest.NewMachine()
	m.Results["dpkg --print-architecture"] = effecttest.Result{Out: []byte("amd64\n")}
	m.Results[guestList] = effecttest.Result{Out: []byte("[]")}
	m.Results[volumeList] = effecttest.Result{Out: []byte("[]")}
	steps, err := Guests(t.Context(), m, []values.Guest{resolvedWith(t, lab, "").WithHostSlot(3)}, release, &effecttest.Out{})
	if err != nil || len(steps) <= firstInstance {
		t.Fatalf("steps = %d, err = %v", len(steps), err)
	}
	vol, ok := steps[firstInstance-1].(object.Object)
	if !ok || vol.Name != "lab-claude" {
		t.Errorf("the step before the guest is %#v, want the volume lab-claude", steps[firstInstance-1])
	}
}
