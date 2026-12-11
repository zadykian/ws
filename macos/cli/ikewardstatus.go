package cli

import (
	"github.com/spf13/cobra"

	"github.com/zadykian/ws/engine"
	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/macos/roles/ikeward"
)

func newIkewardStatusCmd(p enginecli.Env) *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "print ikeward's VPN",
		Long: "It asks sudo, and reads no server's values. It exits 0 where the VPN is on, 5 where off, and 1 " +
			"on any other status, as the VPN may be on with a check that fails.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			code, err := ikeward.Switch{M: p.Machine, Out: c.OutOrStdout()}.Show(c.Context())
			if err != nil || code == 0 {
				return err
			}
			return engine.ExitStatus{Code: code}
		},
	}
}
