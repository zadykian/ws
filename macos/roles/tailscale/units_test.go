package tailscale_test

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/macos/facts"
	"github.com/zadykian/ws/macos/roles/rolestest"
)

// macUnits loads the role's units on a virtual Mac of the user v, and returns them with the lines
// that they print.
func macUnits(t *testing.T, m *effecttest.Machine) ([]kind.Unit, *effecttest.Out) {
	return rolestest.Units(t, m, facts.Mac{User: "v", Home: "/Users/v", VM: true},
		rolestest.Specs(t, "tailscale/units.toml.tmpl"))
}

func TestTailscaleUnitIsOffOnAVirtualMachine(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	units, out := macUnits(t, m)
	if got := rolestest.Changes(t, units[0]); len(got) > 0 {
		t.Errorf("plan on a virtual machine = %q, want none", got)
	}
	if slices.ContainsFunc(m.Calls, func(c string) bool { return strings.Contains(c, "macos tailscale") }) {
		t.Errorf("calls = %q; want no check where the unit is off", m.Calls)
	}
	if !slices.ContainsFunc(out.Lines, func(l string) bool { return strings.Contains(l, "off on this machine") }) {
		t.Errorf("lines = %q; want one that says the unit is off", out.Lines)
	}
}

func TestTheRoleNamesTheCask(t *testing.T) {
	t.Parallel()
	text, err := os.ReadFile("mise.macos.toml")
	if err != nil {
		t.Fatal(err)
	}
	if want := `"brew-cask:tailscale-app" = "latest"`; !strings.Contains(string(text), want) {
		t.Errorf("mise.macos.toml lacks %s", want)
	}
}
