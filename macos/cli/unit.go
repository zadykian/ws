package cli

import (
	"context"
	"errors"

	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/macos/facts"
)

// unitsDir is the root of the Mac's specs, in the checkout that mise's bootstrap runs in.
const unitsDir = "/opt/ws/macos/roles"

// UnitCmd returns ws unit with the Mac's specs and facts. It runs as the user, as mise does on the
// Mac: a change to root's paths goes through sudo, and a read of them asks no password.
func UnitCmd(p enginecli.Env) *cobra.Command { return enginecli.Unit(p, unitSide(p)) }

// unitSide returns the Mac's side of ws unit, with its facts read from p's environment.
func unitSide(p enginecli.Env) enginecli.UnitSide {
	return enginecli.UnitSide{Dir: unitsDir, System: kind.MacOS, ToolsFiles: []string{"mise.toml", "mise.macos.toml"},
		Values: func(ctx context.Context, m effect.Machine) (any, error) {
			if p.Euid == 0 {
				// As root, a unit's file of the home would be root's, and its read would ask nothing.
				return nil, errors.New("run it as yourself, not root")
			}
			f, err := facts.Read(ctx, m, p.Getenv, p.Pwd)
			if err != nil {
				return nil, err
			}
			return f, nil
		},
		User: func(data any) string { return data.(facts.Mac).User }}
}
