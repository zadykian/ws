package cli

import (
	"github.com/spf13/cobra"

	"github.com/zadykian/ws/engine"
	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/internal/ikewardinstall"
	"github.com/zadykian/ws/macos/roles/ikeward"
	"github.com/zadykian/ws/macos/roles/tunnel"
)

// newIkewardStatusCmd returns ws macos ikeward status.
func newIkewardStatusCmd(p enginecli.Env, server *string) *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "print ikeward's VPN, the yield of the tunnel daemons and the guard's reading",
		Long: "It runs sudo " + ikewardinstall.Binary + " status, and prints the networks that each loaded tunnel " +
			"daemon's state names as yielded (" + tunnel.YieldFile + "), and the guard's reading for the server " +
			"that holds " + ikewardKeys + ", or the one --server names, which it refuses where it is none or holds " +
			"none. It exits 0 where ikeward's status gives on and 5 where off. Any other status reads as failing, " +
			"as the VPN may be on with a check that fails, and exits 1: it names off, then on, or install where " +
			ikeward.ConfDir + " is missing. It warns and exits 1 where, while on or failing, the server answers by " +
			"a path, so that it and ikeward take turns on one address, and where the yield and ikeward disagree: " +
			"on with no yield, or a yield while off or failing. Nothing runs while the VPN is on: run it to look.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			s, nameErr := ikewardServer(p, *server)
			if nameErr != nil && *server != "" {
				return nameErr
			}
			code, err := ikeward.Switch{M: p.Machine, Out: c.OutOrStdout()}.Show(c.Context(), s.Name, nameErr)
			if err != nil || code == 0 {
				return err
			}
			return engine.ExitStatus{Code: code}
		},
	}
}
