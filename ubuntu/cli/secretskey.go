package cli

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/zadykian/ws/engine"
	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/internal/agekey"
	"github.com/zadykian/ws/ubuntu/roles/secrets"
)

func newSecretsKeyCmd(p enginecli.Env) *cobra.Command {
	return enginecli.Group("secrets-key", "the secrets role's commands: the age identities that open the secrets",
		procedure("make", "make the secrets key, the host's age identity, once",
			"It seals an age identity by systemd-creds, with the TPM where there is one. A secrets key that "+
				"stands is kept, and one that does not open fails, as its reset is the runbook's. Its recipient goes "+
				"to "+agekey.SecretsKeyPub+".",
			func(context.Context, effect.Out) ([]resource.Resource, error) {
				return secrets.Key(p.Machine), nil
			}),
		newSecretsKeyFleetCmd(p))
}

func newSecretsKeyFleetCmd(p enginecli.Env) *cobra.Command {
	return &cobra.Command{
		Use:   "fleet",
		Short: "seal the fleet key, which opens the shared values, read on standard input",
		Long: "It reads one or two age identities, one a line, which ws macos servers enroll sends. systemd-creds " +
			"seals them as " + secrets.FleetCred + ", with the TPM where there is one. The same identities write nothing.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			if p.Euid != 0 {
				return errors.New("run it as root")
			}
			if p.Console.IsTerminal() {
				return engine.UsageError{Err: errors.New("fleet reads the identities on standard input: ws macos servers enroll sends them")}
			}
			in, err := io.ReadAll(io.LimitReader(c.InOrStdin(), secrets.FleetMax+1))
			defer clear(in)
			if err != nil {
				return fmt.Errorf("cannot read the fleet key: %w", err)
			}
			changed, err := secrets.SealFleet(c.Context(), p.Machine, in)
			if err != nil {
				return err
			}
			word := "unchanged"
			if changed {
				word = "sealed"
			}
			_, err = fmt.Fprintln(c.OutOrStdout(), "the fleet key is "+word)
			return err
		},
	}
}
