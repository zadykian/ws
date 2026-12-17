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

// TestUnitSpecsReadTheSidesToolsFiles: a spec's tool reads the mise files that its side names. A
// side's specs so render the pins of the plain file and of the side's own, never another side's.
func TestUnitSpecsReadTheSidesToolsFiles(t *testing.T) {
	t.Parallel()
	e, _ := unitEnv(t, map[string]string{
		"r/units.toml.tmpl": "[file.a]\npath = \"/etc/{{ tool \"go\" }}-{{ tool \"rg\" }}\"\nsource = \"a\"\n", "r/a": "1\n",
		"r/mise.toml": "[tools]\nrg = \"4.5.6\"\n", "r/mise.guest.toml": "[tools]\ngo = \"1.2.3\"\n",
		"r/mise.host.toml": "[tools]\ngo = \"9.9.9\"\n",
	})
	side := cli.UnitSide{
		Dir: "/nowhere", ToolsFiles: []string{"mise.toml", "mise.guest.toml"},
		Values: func(context.Context, effect.Machine) (any, error) {
			return unitValues{User: "u"}, nil
		},
		Units: &effecttest.Units{},
		Root:  true,
	}
	status, stdout, stderr := clitest.Run(e, []*cobra.Command{cli.Unit(e, side)}, "", "unit", "read", "file/a")
	if status != 0 || !strings.Contains(stdout, "/etc/1.2.3-4.5.6") {
		t.Errorf("status = %d, stdout = %q, stderr = %q; want the file at /etc/1.2.3-4.5.6", status, stdout, stderr)
	}
}
