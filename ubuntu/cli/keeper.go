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

// newKeeperCmd returns ws ubuntu host keeper: the secrets role's commands on a host.
func newKeeperCmd(p enginecli.Env) *cobra.Command {
	return enginecli.Group("keeper", "the secrets role's commands: the age identity that opens the guests' secrets",
		procedure("key", "make the keeper, the host's age identity, once",
			"It makes an age X25519 identity in memory and seals it by systemd-creds as "+secrets.KeeperCred+
				", by --with-key=host+tpm2 where /dev/tpmrm0 is there, else by --with-key=host, and writes its "+
				"recipient to "+agekey.KeeperPub+", 0644. A keeper that stands is opened and discarded, and its "+
				"recipient written again where it differs. One that does not open fails, as its reset is the runbook's.",
			func(context.Context, effect.Out) ([]resource.Resource, error) {
				return secrets.Keeper(p.Machine), nil
			}))
}
