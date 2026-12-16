package cli_test

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/cli/clitest"
	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// activeSpecs are a running service, a running timer after it, and a stopped service.
const activeSpecs = `
[service.a]
unit = "a.service"
run = "running"

[service.b]
unit = "b.timer"
run = "running"
after = "service/a"

[service.c]
unit = "c.service"
run = "stopped"
`

// runActive runs ws unit active on activeSpecs, on a side whose service manager is u.
func runActive(t *testing.T, u effect.Units) (status int, stdout, stderr string) {
	e, _ := unitEnv(t, map[string]string{"r/units.toml.tmpl": activeSpecs})
	side := cli.UnitSide{Dir: "/nowhere", Units: u, Root: true,
		Values: func(context.Context, effect.Machine) (any, error) { return unitValues{User: "u"}, nil }}
	return clitest.Run(e, []*cobra.Command{cli.Unit(e, side)}, "", "unit", "active")
}

func TestUnitActivePassesWhereEachRunningUnitIsActive(t *testing.T) {
	t.Parallel()
	u := &effecttest.Units{States: map[string]effect.UnitState{"a.service": {Active: true}, "b.timer": {Active: true}}}
	status, stdout, stderr := runActive(t, u)
	if status != 0 || stdout != "ws units: each running unit is active\n" || stderr != "" {
		t.Errorf("status = %d, stdout = %q, stderr = %q", status, stdout, stderr)
	}
	if len(u.Calls) != 0 {
		t.Errorf("calls %q; want reads alone", u.Calls)
	}
}

// A timer counts as any unit, and a stopped service is no failure: its unit is not read.
func TestUnitActiveNamesAnInactiveTimer(t *testing.T) {
	t.Parallel()
	u := &effecttest.Units{States: map[string]effect.UnitState{"a.service": {Active: true}}}
	status, stdout, _ := runActive(t, u)
	if status != 1 || stdout != "b.timer is not active\n" {
		t.Errorf("status = %d, stdout = %q; want the timer alone", status, stdout)
	}
}

func TestUnitActiveRefusesASideWithNoServiceManager(t *testing.T) {
	t.Parallel()
	status, _, stderr := runActive(t, nil)
	if status != 1 || !strings.Contains(stderr, "no service manager") {
		t.Errorf("status = %d, stderr = %q", status, stderr)
	}
}

// With two sides, a run outside both run directories reads no unit, and names the two.
func TestUnitActiveNeedsASidesRunDirectory(t *testing.T) {
	t.Parallel()
	e, _ := unitEnv(t, map[string]string{"r/units.toml.tmpl": activeSpecs})
	values := func(context.Context, effect.Machine) (any, error) { return unitValues{User: "u"}, nil }
	root := filepath.Dir(filepath.Dir(e.Getenv("WS_ROLES")))
	one := cli.UnitSide{Name: "guest", Dir: "/nowhere", RunDir: filepath.Join(root, "guest"), Units: &effecttest.Units{}, Values: values}
	two := cli.UnitSide{Name: "host", Dir: "/nowhere", RunDir: filepath.Join(root, "host"), Units: &effecttest.Units{}, Values: values}
	status, stdout, stderr := clitest.Run(e, []*cobra.Command{cli.Unit(e, one, two)}, "", "unit", "active")
	if status != 1 || stdout != "" || !strings.Contains(stderr, "which is no side's run directory") {
		t.Errorf("status = %d, stdout = %q, stderr = %q", status, stdout, stderr)
	}
}
