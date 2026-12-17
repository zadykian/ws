package incus

import (
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/roles/incus/object"
	"github.com/zadykian/ws/ubuntu/values"
)

func TestSharedVolumesAreMadeBeforeTheirGuest(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Results["dpkg --print-architecture"] = effecttest.Result{Out: []byte("amd64\n")}
	m.Results[guestList] = effecttest.Result{Out: []byte("[]")}
	m.Results[volumeList] = effecttest.Result{Out: []byte("[]")}
	steps, err := Guests(t.Context(), m, []values.Guest{resolvedWith(t, lab, "").WithHostSlot(3)}, release, &effecttest.Out{})
	if err != nil || len(steps) <= firstInstance {
		t.Fatalf("steps = %d, err = %v", len(steps), err)
	}
	for i, want := range []string{"lab-claude", "lab-history"} {
		step := steps[firstInstance-2+i]
		if vol, ok := step.(object.Object); !ok || vol.Name != want {
			t.Errorf("step %d before the guest is %#v, want the volume %s", 2-i, step, want)
		}
	}
}
