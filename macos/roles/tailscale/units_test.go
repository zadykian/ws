package tailscale_test

import (
	"os"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/macos/facts"
)

// macUnits loads the role's units on a virtual Mac of the user v.
func macUnits(t *testing.T, m *effecttest.Machine, out *effecttest.Out) []kind.Unit {
	text, err := os.ReadFile("units.toml.tmpl")
	if err != nil {
		t.Fatal(err)
	}
	m.Results["id -u v"] = effecttest.Result{Out: []byte("501\n")}
	m.Results["id -g v"] = effecttest.Result{Out: []byte("20\n")}
	m.Results["dscl . -read /Users/v NFSHomeDirectory"] = effecttest.Result{Out: []byte("NFSHomeDirectory: /Users/v\n")}
	units, err := kind.Load(kind.Env{M: m, Out: out, System: kind.MacOS, User: "v", Self: "/h/ws",
		Data: facts.Mac{User: "v", Home: "/Users/v", VM: true}},
		fstest.MapFS{"tailscale/units.toml.tmpl": &fstest.MapFile{Data: text}})
	if err != nil {
		t.Fatal(err)
	}
	return units
}

func TestTailscaleUnitIsOffOnAVirtualMachine(t *testing.T) {
	t.Parallel()
	m, out := effecttest.NewMachine(), &effecttest.Out{}
	units := macUnits(t, m, out)
	p, err := units[0].Step.Plan(t.Context())
	if err != nil || len(p.Changes) > 0 {
		t.Errorf("plan on a virtual machine = %v, %v; want none", p.Changes, err)
	}
	if slices.ContainsFunc(m.Calls, func(c string) bool { return strings.Contains(c, "macos tailscale") }) {
		t.Errorf("calls = %q; want no check where the unit is off", m.Calls)
	}
	if !slices.ContainsFunc(out.Lines, func(l string) bool { return strings.Contains(l, "off on this machine") }) {
		t.Errorf("lines = %q; want one that says the unit is off", out.Lines)
	}
}

func TestTheRoleNamesTheCaskAndTheUnit(t *testing.T) {
	t.Parallel()
	text, err := os.ReadFile("mise.macos.toml")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"brew-cask:tailscale-app" = "latest"`, `"ws:state/tailscale" = "in-sync"`} {
		if !strings.Contains(string(text), want) {
			t.Errorf("mise.macos.toml lacks %s", want)
		}
	}
}
