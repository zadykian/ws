package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/cli/clitest"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/ubuntu/values"
)

// The paths below are from this package's directory. The roles are its sibling roles, unitsDir in
// the checkout. The guest's conf.d is in its sibling guest, and the tree's root is two levels up.
const (
	rolesDir = "../roles"
	treeRoot = "../.."
	confDir  = "../%s/mise/conf.d"
	// selfPath stands for the running ws, which a spec's self gives.
	selfPath = "/usr/local/bin/ws"
)

// roleFiles are the mise files a role may hold, each loaded by its env. A plain mise.toml loads in
// every env, a link to the [tools] that the sides share. mise.secrets.toml loads under the env
// secrets, which the host's secrets task adds.
var roleFiles = []string{"mise.toml", "mise.guest.toml", "mise.host.toml", "mise.secrets.toml"}

// sideOf returns ws unit's side by its name, guest or host, whose mise files the tests load as a
// run does.
func sideOf(name string) enginecli.UnitSide {
	if name == "host" {
		return hostSide("")
	}
	return unitSide("")
}

// loadGuest loads the guest's specs on e for v, as loadSide does.
func loadGuest(t *testing.T, e kind.Env, v values.Values) []kind.Unit {
	return loadSide(t, "guest", e, v)
}

// loadHost loads the host's specs on e for v, as loadSide does.
func loadHost(t *testing.T, e kind.Env, v values.Host) []kind.Unit { return loadSide(t, "host", e, v) }

// loadSide loads the specs of the side's roles for v, the side's values, and returns their units in
// the order they run. e holds the test's machine, and its systemd, output or inputs where it reads
// them. A test of one side takes that side's loader, which takes no other side's values.
func loadSide(t *testing.T, side string, e kind.Env, v any) []kind.Unit {
	s := sideOf(side)
	e.Data, e.Side, e.Self, e.Hidden, e.ToolsFiles = v, s.Name, selfPath, s.Hidden, s.ToolsFiles
	if e.U == nil {
		e.U = &effecttest.Units{}
	}
	if e.Out == nil {
		e.Out = &effecttest.Out{}
	}
	units, err := kind.Load(e, enginecli.SideRoles(os.DirFS(rolesDir), s.RoleFile))
	if err != nil {
		t.Fatalf("the specs of the %s: %v", side, err)
	}
	return units
}

// specLines returns the names of the units that the side's specs give for v, the side's values.
func specLines(t *testing.T, side string, v any) []string {
	return kind.Names(loadSide(t, side, kind.Env{M: effecttest.NewMachine()}, v))
}

// guestParsed is the guest's values from yml, over the defaults.
func guestParsed(t *testing.T, yml string) values.Values {
	t.Helper()
	v, err := values.Parse([]byte(yml))
	if err != nil {
		t.Fatal(err)
	}
	return v
}

// hostPlaced is hostParsed with each guest placed, as on a host whose Incus holds none yet.
func hostPlaced(t *testing.T, yml string) values.Host {
	t.Helper()
	h := hostParsed(t, yml)
	var err error
	if h.Incus, err = h.Incus.Place(values.Held{}); err != nil {
		t.Fatal(err)
	}
	return h
}

// hostLoaded is the host's values from the files on m, as a run loads them.
func hostLoaded(t *testing.T, m *effecttest.Machine) values.Host {
	t.Helper()
	h, err := values.LoadHost(m, hostVars)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

// sideValues returns the defaults of each side, by its name: what an empty values file gives.
func sideValues() map[string]any {
	return map[string]any{"guest": values.Default(), "host": values.DefaultHost()}
}

// hostOwn are the units of SigNoz. A guest under a host takes SigNoz from the host, so no guest
// loads them.
var hostOwn = []string{
	"state/signoz-password", "compose/signoz", "state/signoz-sync", "service/signoz-trim",
}

func TestOnlyAHostRunsSigNoz(t *testing.T) {
	t.Parallel()
	for side, v := range sideValues() {
		names := specLines(t, side, v)
		for _, unit := range hostOwn {
			if slices.Contains(names, unit) != (side == "host") {
				t.Errorf("the %s's specs: %s is there %v", side, unit, slices.Contains(names, unit))
			}
		}
	}
}

// kernelOwn are the units of a machine with a kernel of its own, a host's. Every guest is a
// container, which shares its host's, so no guest loads them.
var kernelOwn = []string{
	"service/base-swap", "state/base-swap", "state/base-apport", "file/base-kernel", "service/base-kernel",
	"packages/nvidia", "state/nvidia-reboot",
	"packages/wifi", "file/wifi-rule", "state/wifi-power-save",
}

func TestOnlyAHostRunsTheKernelsUnits(t *testing.T) {
	t.Parallel()
	for side, v := range sideValues() {
		names := specLines(t, side, v)
		for _, unit := range kernelOwn {
			if slices.Contains(names, unit) != (side == "host") {
				t.Errorf("the %s's specs: %s is there %v", side, unit, slices.Contains(names, unit))
			}
		}
	}
}

// roleDirs returns the directories of the roles that hold a spec or a mise file, and fails the test
// on a mise file that no env of the server loads.
func roleDirs(t *testing.T) []string {
	entries, err := os.ReadDir(rolesDir)
	if err != nil {
		t.Fatal(err)
	}
	var dirs []string
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		dir := filepath.Join(rolesDir, e.Name())
		files, err := filepath.Glob(filepath.Join(dir, "mise*.toml"))
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range files {
			if !slices.Contains(roleFiles, filepath.Base(f)) {
				t.Errorf("%s: a role's mise files are %s", f, strings.Join(roleFiles, ", "))
			}
		}
		if _, err := os.Stat(filepath.Join(dir, "units.toml.tmpl")); err == nil || len(files) > 0 {
			dirs = append(dirs, e.Name())
		}
	}
	return dirs
}

// TestEachSideHoldsTheUnitsLine holds the root config of each side to the one line that stands for
// its units. No other mise file of the server's may name a package of ws's.
func TestEachSideHoldsTheUnitsLine(t *testing.T) {
	t.Parallel()
	for _, side := range []string{"guest", "host"} {
		clitest.UnitsLine(t, filepath.Join(treeRoot, sideOf(side).RoleFile), treeRoot+"/mise.toml", rolesDir+"/*/mise*.toml")
	}
}

// specSide matches the side that a spec names, in a unit's when or in an eq of its template.
var specSide = regexp.MustCompile(`\b(?:eq side|side\s*=)\s*["'](!?)([^"'\n]*)["']`)

// TestEachSpecRunsOnASide holds each role with a spec to a mise file of a side, which says that the
// side runs the role. A spec with neither beside it would run nowhere, with no error, and so would
// a unit of a side whose file the role lacks.
func TestEachSpecRunsOnASide(t *testing.T) {
	t.Parallel()
	specs, err := filepath.Glob(rolesDir + "/*/units.toml.tmpl")
	if err != nil || len(specs) == 0 {
		t.Fatalf("specs = %v, %v; want the roles'", specs, err)
	}
	for _, spec := range specs {
		var sides []string
		for _, side := range []string{"guest", "host"} {
			if _, err := os.Stat(filepath.Join(filepath.Dir(spec), sideOf(side).RoleFile)); err == nil {
				sides = append(sides, side)
			}
		}
		if len(sides) == 0 {
			t.Errorf("%s runs on no side: add mise.guest.toml or mise.host.toml beside it", spec)
			continue
		}
		text, err := os.ReadFile(spec) //nolint:gosec // a file of the tree, found by the test
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range specSide.FindAllStringSubmatch(string(text), -1) {
			negated, want := m[1] != "", m[2]
			if !slices.ContainsFunc(sides, func(side string) bool { return (side == want) != negated }) {
				t.Errorf("%s: %s holds on no side that runs the role, %v: name one, or add that side's mise file", spec, m[0], sides)
			}
		}
	}
}

// TestTheSideLinksItsRoles holds each side's one conf.d link to the roles. mise loads a role's
// files from a directory of conf.d alone, and a file there in every env. A link elsewhere
// would drop every role's lines with no error.
func TestTheSideLinksItsRoles(t *testing.T) {
	t.Parallel()
	for _, side := range []string{"guest", "host"} {
		clitest.LinksRoles(t, fmt.Sprintf(confDir, side), "../../roles")
	}
	if dirs := roleDirs(t); !slices.Contains(dirs, "base") {
		t.Errorf("the server's roles %v lack base", dirs)
	}
}
