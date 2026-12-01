package cli

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/effect/units"
	"github.com/zadykian/ws/ubuntu/values"
)

// osRelease names the machine's system, which the server's units are written for.
const osRelease = "/etc/os-release"

// unitsDir is the root of the specs, a units.toml.tmpl in each role's directory, in the checkout
// that ws ubuntu SIDE setup makes at /opt/ws. runDir is where mise runs for the guest, and
// hostRunDir for the host: each holds the link to the roles, its lock and its tasks. The host pins
// fnox, which opens its secrets by its secrets key.
const (
	unitsDir   = "/opt/ws/ubuntu/roles"
	runDir     = "/opt/ws/ubuntu/guest"
	hostRunDir = "/opt/ws/ubuntu/host"
)

// UnitCmd returns ws unit with the server's two sides, the guest's and the host's: their specs,
// their values and systemd's units. Each runs in its run directory, and serves the roles that hold
// its mise file. The units write root's paths for Ubuntu 26.04's packages and services, so read and
// write run as root, and on Ubuntu 26.04 alone.
func UnitCmd(p enginecli.Env) *cobra.Command {
	return enginecli.Unit(p, unitSide(guestVars), hostSide(hostVars))
}

// hostSide returns the host's side of ws unit, with its values read from vars.
func hostSide(vars string) enginecli.UnitSide {
	return enginecli.UnitSide{Name: "host", RoleFile: "mise.host.toml", Dir: unitsDir, RunDir: hostRunDir,
		Units: units.OSUnits{}, Root: true, Platform: ubuntu,
		Values: func(_ context.Context, m effect.Machine) (any, error) {
			return values.LoadHost(m, vars)
		},
		Hidden: secretInputs, Task: secretsTask}
}

// unitSide returns the guest's side of ws unit, with its values read from vars. It reads no secret
// input, as its host keeps its secrets and runs the secrets task alone.
func unitSide(vars string) enginecli.UnitSide {
	return enginecli.UnitSide{Name: "guest", RoleFile: "mise.guest.toml", Dir: unitsDir, RunDir: runDir,
		Units: units.OSUnits{}, Root: true, Platform: ubuntu,
		Values: func(_ context.Context, m effect.Machine) (any, error) {
			return values.Load(m, vars)
		},
	}
}

// ubuntu refuses a machine whose /etc/os-release names a system other than Ubuntu 26.04, the one
// that the roles' packages, paths and services are written for. A machine with no such file is
// refused too.
func ubuntu(m effect.Machine) error {
	text, err := m.ReadFile(osRelease)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	var id, version string
	sc := bufio.NewScanner(bytes.NewReader(text))
	for sc.Scan() {
		k, v, ok := strings.Cut(sc.Text(), "=")
		if !ok {
			continue
		}
		v = strings.Trim(v, `"'`)
		switch k {
		case "ID":
			id = v
		case "VERSION_ID":
			version = v
		}
	}
	if id != "ubuntu" || version != "26.04" {
		return fmt.Errorf("the server's units are written for Ubuntu 26.04 alone, not %q %q", id, version)
	}
	return nil
}
