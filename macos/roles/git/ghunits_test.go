package git_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/macos/facts"
	"github.com/zadykian/ws/macos/roles/rolestest"
)

// ghUnits are the units that ask GitHub.
var ghUnits = []string{"state/gh-login", "state/gh-sign-key"}

// CI's Mac holds no login and no browser, so the units that ask GitHub are off there.
func TestGhUnitsAreOffOnAVirtualMachine(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	units, out := loadUnits(t, m, facts.Mac{User: "v", Home: "/Users/v", VM: true})
	for _, name := range ghUnits {
		if got := rolestest.Changes(t, rolestest.Unit(t, units, name)); len(got) > 0 {
			t.Errorf("%s: plan on a virtual machine = %q, want none", name, got)
		}
	}
	for _, call := range m.Calls {
		if strings.Contains(call, "macos git") {
			t.Errorf("call %q; want none of the units that are off", call)
		}
	}
	if n := len(slices.DeleteFunc(slices.Clone(out.Lines), func(l string) bool { return !strings.Contains(l, "off on this machine") })); n != len(ghUnits) {
		t.Errorf("lines = %q; want one that says each unit is off", out.Lines)
	}
}
