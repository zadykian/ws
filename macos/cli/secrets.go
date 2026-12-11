package cli

import (
	"errors"
	"os/signal"
	"syscall"

	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/macos/roles/secrets"
)

func newSecretsCmd(p enginecli.Env, server *string) *cobra.Command {
	return enginecli.Group("secrets", "the commands of the secrets repository, which fnox keeps",
		newSecretsInitCmd(p, server), newSecretsAddCmd(p, server))
}

func newSecretsInitCmd(p enginecli.Env, server *string) *cobra.Command {
	return &cobra.Command{
		Use:   "init",
		Short: "set the secrets repository up with the Nano and a backup key",
		Long: "Have the YubiKey Nano at hand: making its age identity asks its PIN and a touch. Where " +
			"fnox.toml is missing, it makes a backup key and prints its secret line once: keep that line safe. " +
			"Run it again once a release of ws declares a new input, which it adds by a pull request.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			if p.Euid == 0 {
				return errors.New("run it as yourself, not root")
			}
			if *server != "" {
				return errors.New("init takes no --server")
			}
			// A Ctrl-C or a SIGTERM ends the context, not ws, so that init still removes its clone.
			ctx, stop := signal.NotifyContext(c.Context(), syscall.SIGINT, syscall.SIGTERM)
			defer stop()
			return secrets.Init{M: p.Machine, Getenv: p.Getenv, Out: c.OutOrStdout(), In: c.InOrStdin(),
				Tree: secrets.Tree}.Run(ctx)
		},
	}
}
