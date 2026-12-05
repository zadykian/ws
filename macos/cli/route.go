package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/zadykian/ws/engine"
	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/step"
	"github.com/zadykian/ws/macos/roles/networks"
)

// newTunnelLoadedCmd returns ws macos tunnel loaded.
func newTunnelLoadedCmd(p enginecli.Env, server *string) *cobra.Command {
	return &cobra.Command{
		Use:   "loaded",
		Short: "succeed where launchd has the tunnel's daemon loaded",
		Long:  "Anyone may read launchd's system domain, so it needs no sudo.",
		Args:  cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			d, err := daemonOf(p.Machine, *server)
			if err != nil {
				return err
			}
			if _, err := p.Machine.Run(c.Context(), "launchctl", "print", "system/"+d.Label); err != nil {
				return fmt.Errorf("launchd has not loaded the daemon %s", d.Label)
			}
			return nil
		},
	}
}

// newResolverCmd returns ws macos resolver.
func newResolverCmd(p enginecli.Env) *cobra.Command {
	var check bool
	c := &cobra.Command{
		Use:   "resolver DOMAIN [ADDRESS...]",
		Short: "send DOMAIN's names to the nameservers, or drop it",
		Long:  "It has macOS ask the nameservers for DOMAIN, or drop the file of DOMAIN where it gets none.",
		Args:  cobra.MinimumNArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			return runRoute(c, check, func(out effect.Out) step.Step {
				return &networks.Resolver{Domain: args[0], Addresses: args[1:], M: p.Machine, Out: out}
			})
		},
	}
	c.Flags().BoolVar(&check, "check", false, "print each change and make none")
	return c
}

// runRoute runs the step that build makes, alone, with the command's lines. Under check it prints
// each change and makes none.
func runRoute(c *cobra.Command, check bool, build func(effect.Out) step.Step) error {
	term := effect.NewTerminal(c.ErrOrStderr())
	defer term.Flush()
	out := linesOf(term, c.CommandPath())
	_, err := step.RunWith(c.Context(), []step.Step{build(out)}, step.Options{Observer: out, Check: check})
	return engine.Cause(err)
}
