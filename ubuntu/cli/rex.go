package cli

import (
	"context"
	"io"

	"github.com/spf13/cobra"

	"github.com/zadykian/ws/engine"
	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/internal/rexmod"
	"github.com/zadykian/ws/ubuntu/roles/rex"
)

// newRexCmd returns ws ubuntu guest rex: the procedures that the rex role's units run, and its has.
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
			}), newRexLoadedCmd())
}

// newRexLoadedCmd returns ws ubuntu guest rex loaded.
func newRexLoadedCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "loaded",
		Short: "say by the exit status whether the init.lua on stdin loads ws's Lua module at its top",
		Long: "It exits 0 where " + rexmod.Line + " comes before any line of root's own, blank lines and " +
			"comments aside, and 1 where the text lacks it. It exits 2 with the reason where the line sits " +
			"below a line of root's own or comes twice, as ws's binds would then win over theirs. The rex " +
			"role's unit of the line runs it, and refuses the file on 2.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			text, err := io.ReadAll(c.InOrStdin())
			holds := false
			if err == nil {
				holds, err = rexmod.Loaded(string(text))
			}
			switch {
			case err != nil:
				return engine.ExitStatus{Code: 2, Err: err}
			case !holds:
				return engine.ExitStatus{Code: 1}
			}
			return nil
		},
	}
}
