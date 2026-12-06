package cli

import (
	"context"

	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/ubuntu/roles/rex"
)

// newRexCmd returns ws ubuntu guest rex: the procedure that the rex role's unit runs.
func newRexCmd(p enginecli.Env) *cobra.Command {
	return enginecli.Group("rex", "the rex role's procedures, which its units run",
		procedure("skill", "have rex skill setup write Rex's skill and hook for claude where it would change them",
			"It runs rex skill setup --agent claude --session-naming as root where the dry run of that setup names a "+
				"change, as after an upgrade of Rex. A skill named rex that Rex did not write fails it, by its path "+
				"(ubuntu/roles/rex/README.md#the-skill). The rex role's run state runs it as root.",
			func(context.Context, effect.Out) ([]resource.Resource, error) {
				return []resource.Resource{rex.Skill{M: p.Machine, User: rootUser}}, nil
			}),
		procedure("config", "have root's Rex read its config again where ws's files changed",
			"It runs rex config reload as root where the SHA-256 of "+rex.Module+" or of "+rex.Init+" differs from "+
				"the stamp "+rex.Stamp+", and then writes the stamp. Where rex server status says no server runs, "+
				"it writes the stamp alone, as the server reads both files at its start. A fork plans nothing "+
				"(ubuntu/roles/rex/README.md#the-config). The rex role's run state runs it as root.",
			func(context.Context, effect.Out) ([]resource.Resource, error) {
				return []resource.Resource{rex.Config{M: p.Machine, User: rootUser}}, nil
			}))
}
