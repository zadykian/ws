package incus

import (
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/values"
)

// A guest's GPU switch is its own values': Guests reads it off the resolved guest.
func TestGuestsGiveTheGPUToAGuestWhoseValuesSetIt(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Results["dpkg --print-architecture"] = effecttest.Result{Out: []byte("amd64\n")}
	m.Results[guestList] = effecttest.Result{Out: []byte("[]")}
	m.Results[volumeList] = effecttest.Result{Out: []byte("[]")}
	guest := resolvedWith(t, lab, "WS_NVIDIA_GPU_ENABLED: true\n")
	alias, err := Image{M: m}.Alias(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	m.Results["incus launch local:"+alias+" lab"] = effecttest.Result{}
	steps, err := Guests(t.Context(), m, []values.Guest{guest}, release, &effecttest.Out{})
	if err != nil {
		t.Fatal(err)
	}
	changes, err := chainOf(t, steps, 0)[firstInstance].Plan(t.Context())
	if err != nil || len(changes) != 1 {
		t.Fatalf("changes = %v, err = %v", changes, err)
	}
	if err := changes[0].Apply(t.Context()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(m.Inputs[0], "vendorid") {
		t.Errorf("the guest's YAML lacks the gpu device:\n%s", m.Inputs[0])
	}
}
