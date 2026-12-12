package cli

import (
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// A host that names the pool's device keeps root's group unchanged, by the unit and by the command.
func TestIncusLVMIsOffWhereThePoolSourceIsSet(t *testing.T) {
	m := effecttest.NewMachine()
	units, out := cableUnits(t, m, "---\nWS_INCUS_POOL_SOURCE: /dev/loop9\n")
	if got := applyUnit(t, units, "state/incus-lvm"); got != nil {
		t.Errorf("plan %q, want none", got)
	}
	if !slices.ContainsFunc(out.Lines, func(l string) bool { return strings.Contains(l, "state/incus-lvm: off on this machine") }) {
		t.Errorf("out %q, want the unit said off", out.Lines)
	}
	m.Files["/etc/ws/values.yml"] = []byte("---\nWS_INCUS_POOL_SOURCE: /dev/loop9\n")
	if err := runIncus(m, "lvm"); err != nil || slices.ContainsFunc(m.Calls, func(c string) bool { return strings.Contains(c, "lsblk") }) {
		t.Errorf("lvm = %v, calls %q; want nothing read", err, m.Calls)
	}
}
