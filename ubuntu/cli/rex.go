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

func newRexCmd(p enginecli.Env) *cobra.Command {
	return enginecli.Group("rex", "the rex role's procedures, which its units run",
		procedure("skill", "have rex skill setup write Rex's skill and hook for claude where it would change them",
			"It runs rex skill setup --agent claude --session-naming as root where its dry run names a change, as "+
				"after an upgrade of Rex. A skill named rex that Rex did not write fails it.",
			func(context.Context, effect.Out) ([]resource.Resource, error) {
				return []resource.Resource{rex.Skill{M: p.Machine, User: rootUser}}, nil
			}),
		procedure("config", "have root's Rex read its config again where ws's files changed",
			"It runs rex config reload as root where "+rex.Module+" or "+rex.Init+" changed since the last "+
				"reload. Where no Rex server runs, it reloads nothing, as a server reads both files at its start. A "+
				"fork plans nothing.",
			func(context.Context, effect.Out) ([]resource.Resource, error) {
				return []resource.Resource{rex.Config{M: p.Machine, User: rootUser}}, nil
			}), newRexLoadedCmd())
}

func newRexLoadedCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "loaded",
		Short: "say by the exit status whether the init.lua on stdin loads ws's Lua module at its top",
		Long: "It exits 0 where " + rexmod.Line + " comes before any line of root's own, blank lines and " +
			"comments aside, and 1 where the text lacks it. It exits 2 where the line sits below a line of " +
			"root's own or comes twice, as ws's binds would then win over theirs.",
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
