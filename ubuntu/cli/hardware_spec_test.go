package cli

import (
	"os"
	"testing"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/engine/core/step"
	"github.com/zadykian/ws/ubuntu/roles/rolestest"
	"github.com/zadykian/ws/ubuntu/values"
)

// The roles that need hardware, a GPU or a board, are tried on the fake machine alone. No machine
// of the tests has that hardware to spare.

// pciDevices holds a directory per PCI device, as sysfs lists them.
const pciDevices = "/sys/bus/pci/devices"

// hostSteps loads the host's specs with the defaults' values on m, and returns their units in the
// order they run.
func hostSteps(t *testing.T, m *effecttest.Machine, out *effecttest.Out) []kind.Unit {
	v, err := values.ParseHost(nil)
	if err != nil {
		t.Fatal(err)
	}
	return loadSpecs(t, kind.Env{M: m, U: &effecttest.Units{}, Out: out, Data: v, Side: "host", Self: selfPath})
}

// guestUnits loads the guest's specs for the values in yml on m, and returns their units in the
// order they run, with what they say on out.
func guestUnits(t *testing.T, m *effecttest.Machine, yml string) ([]kind.Unit, *effecttest.Out) {
	v, err := values.Parse([]byte(yml))
	if err != nil {
		t.Fatal(err)
	}
	out := &effecttest.Out{}
	return loadSpecs(t, kind.Env{M: m, U: &effecttest.Units{}, Out: out, Data: v, Side: "guest", Self: selfPath}), out
}

// hostUnits loads the host's specs for the values in yml on m, and returns their units in the
// order they run, with what they say on out.
func hostUnits(t *testing.T, m *effecttest.Machine, yml string) ([]kind.Unit, *effecttest.Out) {
	v := hostParsed(t, yml)
	var err error
	if v.Incus, err = v.Incus.Place(values.Held{}); err != nil {
		t.Fatal(err)
	}
	out := &effecttest.Out{}
	return loadSpecs(t, kind.Env{M: m, U: &effecttest.Units{}, Out: out, Data: v, Side: "host", Self: selfPath}), out
}

// applyUnit plans the unit name of units and applies its plan, and returns its changes' headlines.
func applyUnit(t *testing.T, units []kind.Unit, name string) []string {
	u := rolestest.Unit(t, units, name)
	p := rolestest.Plan(t, u)
	if err := u.Step.Apply(t.Context(), p); err != nil {
		t.Fatalf("apply %s: %v", name, err)
	}
	return headlines(p)
}

// loadSpecs loads the specs of the roles that hold the mise file of e's side, on e, and returns
// their units in the order they run.
func loadSpecs(t *testing.T, e kind.Env) []kind.Unit {
	s := sideOf(e.Side)
	e.ToolsFiles = s.ToolsFiles
	units, err := kind.Load(e, enginecli.SideRoles(os.DirFS(rolesDir), s.RoleFile))
	if err != nil {
		t.Fatalf("the specs: %v", err)
	}
	return units
}

// planned plans the unit name of units, and returns its changes' headlines.
func planned(t *testing.T, units []kind.Unit, name string) ([]string, error) {
	p, err := rolestest.Unit(t, units, name).Step.Plan(t.Context())
	return headlines(p), err
}

// headlines returns the headline of each change of p.
func headlines(p step.Plan) []string {
	var got []string
	for _, c := range p.Changes {
		got = append(got, step.Headline(c))
	}
	return got
}

// withPCI gives the machine one more PCI device of the class and the vendor.
func withPCI(m *effecttest.Machine, slot, class, vendor string) {
	dev := pciDevices + "/" + slot
	m.Dirs[pciDevices], m.Dirs[dev] = 0o755, 0o755
	m.Files[dev+"/class"], m.Files[dev+"/vendor"] = []byte(class+"\n"), []byte(vendor+"\n")
}
