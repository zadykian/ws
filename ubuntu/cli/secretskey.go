package cli

import (
	"context"

	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/internal/agekey"
	"github.com/zadykian/ws/ubuntu/roles/secrets"
)

func newSecretsKeyCmd(p enginecli.Env) *cobra.Command {
	return enginecli.Group("secrets-key", "the secrets role's commands: the age identity that opens the guests' secrets",
		procedure("make", "make the secrets key, the host's age identity, once",
			"It seals an age identity by systemd-creds, with the TPM where there is one. A secrets key that "+
				"stands is kept, and one that does not open fails, as its reset is the runbook's. Its recipient goes "+
				"to "+agekey.SecretsKeyPub+".",
			func(context.Context, effect.Out) ([]resource.Resource, error) {
				return secrets.Key(p.Machine), nil
			}))
}
