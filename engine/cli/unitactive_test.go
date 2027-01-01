package cli_test

import (
	"context"
	"errors"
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

// composeSpecs are activeSpecs and a compose project p, whose compose.yaml keeps s running.
const composeSpecs = activeSpecs + `
[compose.p]
dir = "/srv/p"
project = "p"
`

// composePs is the read of the running containers of p.
const composePs = "docker compose --project-name p ps --status running --format json"

// runActive runs ws unit active on activeSpecs, on a side whose service manager is u.
func runActive(t *testing.T, u effect.Units) (status int, stdout, stderr string) {
	e, _ := unitEnv(t, map[string]string{"r/units.toml.tmpl": activeSpecs})
	return runActiveIn(e, u)
}

// soundInspect answers the read of the restarts of s, which has none.
var soundInspect = effecttest.Result{Out: []byte("s 0 2027-01-01T00:00:00Z\n")}

// runActiveCompose runs ws unit active on composeSpecs, where Docker answers the read of p by ps and
// the read of its restarts by inspect.
func runActiveCompose(t *testing.T, u effect.Units, ps, inspect effecttest.Result) (status int, stdout, stderr string) {
	e, m := unitEnv(t, map[string]string{"r/units.toml.tmpl": composeSpecs})
	m.Files["/srv/p/compose.yaml"] = []byte("services:\n  s:\n    image: busybox\n    restart: unless-stopped\n")
	m.Results[composePs] = ps
	m.Starts["docker container inspect"] = inspect
	return runActiveIn(e, u)
}

func runActiveIn(e cli.Env, u effect.Units) (status int, stdout, stderr string) {
	side := cli.UnitSide{Dir: "/nowhere", Units: u, Root: true,
		Values: func(context.Context, effect.Machine) (any, error) { return unitValues{User: "u"}, nil }}
	return clitest.Run(e, []*cobra.Command{cli.Unit(e, side)}, "", "unit", "active")
}

func TestUnitActivePassesWhereEachRunningUnitIsActive(t *testing.T) {
	t.Parallel()
	u := &effecttest.Units{States: map[string]effect.UnitState{"a.service": {Active: true}, "b.timer": {Active: true}}}
	status, stdout, stderr := runActive(t, u)
	if status != 0 || stdout != "ws units: each unit and container that ws keeps running is well\n" || stderr != "" {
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

func TestUnitActiveReadsComposeProjects(t *testing.T) {
	t.Parallel()
	u := &effecttest.Units{States: map[string]effect.UnitState{"a.service": {Active: true}, "b.timer": {Active: true}}}
	for _, c := range []struct {
		name, ps, stdout string
		status           int
	}{
		{"healthy", `{"ID":"1","Service":"s","Health":"healthy"}`, "ws units: each unit and container that ws keeps running is well\n", 0},
		{"unhealthy", `{"ID":"1","Service":"s","Health":"unhealthy"}`, "p: s is unhealthy\n", 1},
		{"stopped", "", "p: s is not running\n", 1},
	} {
		status, stdout, stderr := runActiveCompose(t, u, effecttest.Result{Out: []byte(c.ps)}, soundInspect)
		if status != c.status || stdout != c.stdout || stderr != "" {
			t.Errorf("%s: status = %d, stdout = %q, stderr = %q; want %d, %q", c.name, status, stdout, stderr, c.status, c.stdout)
		}
	}
}

// Where Docker is down, the units' lines print, and the read's error goes to standard error.
func TestUnitActiveNamesUnitsWhereDockerIsDown(t *testing.T) {
	t.Parallel()
	u := &effecttest.Units{States: map[string]effect.UnitState{"b.timer": {Active: true}}}
	status, stdout, stderr := runActiveCompose(t, u, effecttest.Result{Err: errors.New("no Docker daemon")}, soundInspect)
	if status != 1 || stdout != "a.service is not active\n" || !strings.Contains(stderr, "compose/p: no Docker daemon") {
		t.Errorf("status = %d, stdout = %q, stderr = %q", status, stdout, stderr)
	}
}

// Where the read of the restarts fails, the faults that the read of p showed print beside its error.
func TestUnitActiveNamesFaultsBesideAFailedRead(t *testing.T) {
	t.Parallel()
	u := &effecttest.Units{States: map[string]effect.UnitState{"a.service": {Active: true}, "b.timer": {Active: true}}}
	status, stdout, stderr := runActiveCompose(t, u, effecttest.Result{Out: []byte(`{"ID":"1","Service":"s","Health":"unhealthy"}`)},
		effecttest.Result{Err: errors.New("no such container")})
	if status != 1 || stdout != "p: s is unhealthy\n" || !strings.Contains(stderr, "compose/p: no such container") {
		t.Errorf("status = %d, stdout = %q, stderr = %q", status, stdout, stderr)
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
