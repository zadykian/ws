// Package cli holds ws macos, the Mac's commands, which its roles' units and the user run.
package cli

import (
	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
)

// Command returns ws macos.
func Command(p enginecli.Env) *cobra.Command {
	var server string
	g := enginecli.Group("macos", "the commands for a Mac",
		newValuesCmd(p, &server),
		newServersCmd(p, &server), newCableCmd(p), newSSHCmd(p), newGitCmd(p), newRexCmd(),
		newClaudeCmd(p),
		newSecretsCmd(p, &server), newIkewardCmd(p, &server), newVPNCmd(p, &server), newTailscaleCmd(p), newSetupCmd(p, &server, liveSetup()),
		newUpgradeCmd(p, &server), newDoctorCmd(p, &server))
	g.PersistentFlags().StringVar(&server, "server", "", "the server to act on, which may be left out where there is one")
	return g
}
