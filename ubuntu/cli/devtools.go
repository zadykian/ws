package cli

import (
	"context"

	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/ubuntu/roles/devtools"
)

// newDevtoolsCmd returns ws ubuntu guest devtools: the procedures that the devtools role's units
// run.
func newDevtoolsCmd(p enginecli.Env) *cobra.Command {
	return enginecli.Group("devtools", "the devtools role's procedures, which its units run", newGHLoginCmd(p))
}

// newGHLoginCmd returns ws ubuntu guest devtools gh-login.
func newGHLoginCmd(p enginecli.Env) *cobra.Command {
	return procedure("gh-login", "log gh in to github.com as root, by "+devtools.TokenVar+" of the secrets task's run",
		"gh logs in as root by "+devtools.TokenVar+", which only the secrets task's run sets, and which it "+
			"takes on its input (ubuntu/roles/devtools/README.md#gh). A run or a plan without it leaves gh's "+
			"login unchanged, as an empty one does. The devtools role's run state runs it.",
		func(_ context.Context, _ effect.Out) ([]resource.Resource, error) {
			return []resource.Resource{devtools.GHLogin{M: p.Machine, U: rootUser,
				Token: devtools.RunToken(p.TaskEnv(secretsTask)), Hidden: secretInputs}}, nil
		})
}
