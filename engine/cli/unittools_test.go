package cli_test

import (
	"context"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/cli/clitest"
	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// TestUnitSpecsReadTheSidesToolsFile: a spec's tool reads the mise file that its side names, so
// that a side's specs render the versions that its own [tools] pin.
func TestUnitSpecsReadTheSidesToolsFile(t *testing.T) {
	e, _ := unitEnv(t, map[string]string{
		"r/units.toml.tmpl": "[file.a]\npath = \"/etc/{{ tool \"go\" }}\"\nsource = \"a\"\n", "r/a": "1\n",
		"r/mise.guest.toml": "[tools]\ngo = \"1.2.3\"\n", "r/mise.host.toml": "[tools]\ngo = \"9.9.9\"\n",
	})
	side := cli.UnitSide{
		Dir: "/nowhere", ToolsFile: "mise.guest.toml",
		Values: func(context.Context, effect.Machine) (any, error) {
			return unitValues{User: "u"}, nil
		},
		Units: &effecttest.Units{},
		Root:  true,
	}
	status, stdout, stderr := clitest.Run(e, []*cobra.Command{cli.Unit(e, side)}, "", "unit", "read", "file/a")
	if status != 0 || !strings.Contains(stdout, "/etc/1.2.3") {
		t.Errorf("status = %d, stdout = %q, stderr = %q; want the file at /etc/1.2.3", status, stdout, stderr)
	}
}
