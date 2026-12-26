package cli

import (
	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
)

func newSSHCmd(p enginecli.Env) *cobra.Command {
	return enginecli.Group("ssh", "the commands of ssh's units, of its config and of the doctor's check of a card",
		newSSHIncludedCmd(), newSSHCardCmd(p), newSSHAwaitCmd(p))
}
