package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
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
