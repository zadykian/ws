package cli

import (
	"context"
	"fmt"
	"os/signal"
	"syscall"

	"github.com/spf13/cobra"

	"github.com/zadykian/ws/engine"
	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/macos/roles/vpn"
)

// noVPN is the line where no VPN profile of ws stands.
const noVPN = "no VPN profile of ws stands"

func newVPNOnCmd(p enginecli.Env) *cobra.Command {
	return &cobra.Command{
		Use:   "on",
		Short: "turn the VPN on, and wait for it to connect",
		Long: "It asks no password, and changes nothing where the VPN is on already. Where the VPN does not " +
			"connect in 30 seconds, it turns it off again, and fails.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			// A Ctrl-C or a SIGTERM ends the context, not ws, so that a failed on still goes back.
			ctx, stop := signal.NotifyContext(c.Context(), syscall.SIGINT, syscall.SIGTERM)
			defer stop()
			stands, err := vpnStands(ctx, p)
			if err != nil {
				return err
			}
			if !stands {
				return fmt.Errorf("%s: run ws macos vpn install first", noVPN)
			}
			return vpnSwitch(c, p).On(ctx)
		},
	}
}

func newVPNOffCmd(p enginecli.Env) *cobra.Command {
	return &cobra.Command{
		Use:   "off",
		Short: "turn the VPN off",
		Long:  "It asks no password, and changes nothing where the VPN is off or no profile stands.",
		Args:  cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			stands, err := vpnStands(c.Context(), p)
			if err != nil {
				return err
			}
			if !stands {
				_, err := fmt.Fprintln(c.OutOrStdout(), noVPN+": off changes nothing")
				return err
			}
			return vpnSwitch(c, p).Off(c.Context())
		},
	}
}

func newVPNStatusCmd(p enginecli.Env) *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "print the VPN's state",
		Long: "It asks no password. It exits 0 where the VPN is on, 5 where off or where no profile stands, and 1 " +
			"on any other state, as while it connects.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			stands, err := vpnStands(c.Context(), p)
			if err != nil {
				return err
			}
			if !stands {
				if _, err := fmt.Fprintln(c.OutOrStdout(), noVPN+": run ws macos vpn install"); err != nil {
					return err
				}
				return engine.ExitStatus{Code: vpn.StatusOff}
			}
			code, err := vpnSwitch(c, p).Show(c.Context())
			if err != nil || code == vpn.StatusOn {
				return err
			}
			return engine.ExitStatus{Code: code}
		},
	}
}

func vpnSwitch(c *cobra.Command, p enginecli.Env) vpn.Switch {
	return vpn.Switch{M: p.Machine, Out: c.OutOrStdout()}
}

// vpnStands reports whether the VPN's profile stands, which the switch takes.
func vpnStands(ctx context.Context, p enginecli.Env) (bool, error) {
	seen, err := vpn.Present(ctx, p.Machine)
	return err == nil && seen.Holds(), err
}
