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
	return enginecli.Group("rex", "the rex role's procedure, which its unit runs",
		procedure("skill", "have rex skill setup write Rex's skill and hook for claude where it would change them",
			"It runs rex skill setup --agent claude --session-naming as root where the dry run of that setup names a "+
				"change, as after an upgrade of Rex. A skill named rex that Rex did not write fails it, by its path "+
				"(ubuntu/roles/rex/README.md#the-skill). The rex role's run state runs it as root.",
			func(context.Context, effect.Out) ([]resource.Resource, error) {
				return []resource.Resource{rex.Skill{M: p.Machine, User: rootUser}}, nil
			}))
}
