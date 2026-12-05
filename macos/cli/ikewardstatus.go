package cli

import (
	"github.com/spf13/cobra"

	"github.com/zadykian/ws/engine"
	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/internal/ikewardinstall"
	"github.com/zadykian/ws/macos/roles/ikeward"
)

// newIkewardStatusCmd returns ws macos ikeward status.
func newIkewardStatusCmd(p enginecli.Env) *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "print ikeward's VPN",
		Long: "It runs sudo " + ikewardinstall.Binary + " status, and prints its text. It exits 0 where ikeward's " +
			"status gives on and 5 where off. Any other status reads as failing, as the VPN may be on with a " +
			"check that fails, and exits 1: it names off, then on, or install where " + ikeward.ConfDir +
			" is missing. It reads no values.",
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
