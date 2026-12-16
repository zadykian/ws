package tailscale_test

import (
	"os"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/engine/core/step"
	"github.com/zadykian/ws/macos/facts"
)

// The unit's lines through the binary that runs the tree, with the PATH that a state's run gives.
const (
	command = "env PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin /h/ws macos tailscale set"
	check   = command + " --check"
)

// macUnits loads the role's units on a Mac of the user v, a virtual machine where vm is set.
func macUnits(t *testing.T, m *effecttest.Machine, out *effecttest.Out, vm bool) []kind.Unit {
	text, err := os.ReadFile("units.toml.tmpl")
	if err != nil {
		t.Fatal(err)
	}
	m.Results["id -u v"] = effecttest.Result{Out: []byte("501\n")}
	m.Results["id -g v"] = effecttest.Result{Out: []byte("20\n")}
	m.Results["dscl . -read /Users/v NFSHomeDirectory"] = effecttest.Result{Out: []byte("NFSHomeDirectory: /Users/v\n")}
	units, err := kind.Load(kind.Env{M: m, Out: out, System: kind.MacOS, User: "v", Self: "/h/ws",
		Data: facts.Mac{User: "v", Home: "/Users/v", VM: vm}},
		fstest.MapFS{"tailscale/units.toml.tmpl": &fstest.MapFile{Data: text}})
	if err != nil {
		t.Fatal(err)
	}
	return units
}

// wrongCheck is the error of a check that finds a change due.
func wrongCheck() error { return os.ErrInvalid }

func TestTailscaleUnitRunsAsTheUserThroughSelf(t *testing.T) {
	t.Parallel()
	m, out := effecttest.NewMachine(), &effecttest.Out{}
	m.After = map[string]map[string]effecttest.Result{}
	m.Results[check] = effecttest.Result{Err: wrongCheck()}
	m.Results[command] = effecttest.Result{}
	m.After[command] = map[string]effecttest.Result{check: {}}
	units := macUnits(t, m, out, false)
	if names := kind.Names(units); !slices.Equal(names, []string{"state/tailscale"}) {
		t.Fatalf("units = %v, want state/tailscale alone", names)
	}
	if _, err := step.Run(t.Context(), kind.Steps(units), out, false); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(m.Calls, "run "+check) || !slices.Contains(m.Calls, "run "+command) {
		t.Errorf("calls = %q, want the check and the command, both as the user", m.Calls)
	}
	for _, call := range m.Calls {
		if strings.HasPrefix(call, "root ") {
			t.Errorf("call %q went through sudo; want none", call)
		}
	}
	m.Calls = nil
	if p, err := units[0].Step.Plan(t.Context()); err != nil || len(p.Changes) > 0 {
		t.Errorf("second plan = %v, %v; want none", p.Changes, err)
	}
}

func TestTailscaleUnitIsOffOnAVirtualMachine(t *testing.T) {
	t.Parallel()
	m, out := effecttest.NewMachine(), &effecttest.Out{}
	units := macUnits(t, m, out, true)
	p, err := units[0].Step.Plan(t.Context())
	if err != nil || len(p.Changes) > 0 {
		t.Errorf("plan on a virtual machine = %v, %v; want none", p.Changes, err)
	}
	if slices.Contains(m.Calls, "run "+check) {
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
