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
	"github.com/zadykian/ws/macos/values"
)

// noVPN is the line where no VPN profile of ws stands.
const noVPN = "no VPN profile of ws stands"

func newVPNOnCmd(p enginecli.Env, server *string) *cobra.Command {
	return &cobra.Command{
		Use:   "on",
		Short: "turn the VPN on, and wait for it to connect",
		Long: "It takes the profile of the server that --server names, or else the one profile that stands. It " +
			"asks no password, and changes nothing where the VPN is on already. Where the VPN does not connect " +
			"in 30 seconds, it turns it off again, and fails.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			// A Ctrl-C or a SIGTERM ends the context, not ws, so that a failed on still goes back.
			ctx, stop := signal.NotifyContext(c.Context(), syscall.SIGINT, syscall.SIGTERM)
			defer stop()
			name, err := vpnTarget(ctx, p, *server)
			if err != nil {
				return err
			}
			if name == "" {
				return fmt.Errorf("%s: run ws macos vpn install first", noVPN)
			}
			return vpnSwitch(c, p, name).On(ctx)
		},
	}
}

func newVPNOffCmd(p enginecli.Env, server *string) *cobra.Command {
	return &cobra.Command{
		Use:   "off",
		Short: "turn the VPN off",
		Long: "It takes the profile of the server that --server names, or else the one profile that stands. It " +
			"asks no password, and changes nothing where the VPN is off or no profile stands.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			name, err := vpnTarget(c.Context(), p, *server)
			if err != nil {
				return err
			}
			if name == "" {
				_, err := fmt.Fprintln(c.OutOrStdout(), noVPN+": off changes nothing")
				return err
			}
			return vpnSwitch(c, p, name).Off(c.Context())
		},
	}
}

func newVPNStatusCmd(p enginecli.Env, server *string) *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "print the VPN's state",
		Long: "It takes the profile of the server that --server names, or else the one profile that stands, and " +
			"asks no password. It exits 0 where the VPN is on, 5 where off or where no profile stands, and 1 on " +
			"any other state, as while it connects.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			name, err := vpnTarget(c.Context(), p, *server)
			if err != nil {
				return err
			}
			if name == "" {
				if _, err := fmt.Fprintln(c.OutOrStdout(), noVPN+": run ws macos vpn install"); err != nil {
					return err
				}
				return engine.ExitStatus{Code: vpn.StatusOff}
			}
			code, err := vpnSwitch(c, p, name).Show(c.Context())
			if err != nil || code == vpn.StatusOn {
				return err
			}
			return engine.ExitStatus{Code: code}
		},
	}
}

func vpnSwitch(c *cobra.Command, p enginecli.Env, name string) vpn.Switch {
	return vpn.Switch{M: p.Machine, Out: c.OutOrStdout(), Name: name}
}

// vpnTarget returns the server whose VPN the switch takes: server where it names one whose
// profile stands, or else the one server of the fleet whose profile stands. It returns no name
// where none stands, and refuses where several do.
func vpnTarget(ctx context.Context, p enginecli.Env, server string) (string, error) {
	dir := values.ServersDir(p.Getenv, p.Pwd)
	fleet := values.ReadFleet(p.Machine, dir)
	names := []string{server}
	if server == "" {
		if fleet.NamesErr != nil {
			return "", fleet.NamesErr
		}
		names = fleet.Names()
	} else if err := knownServer(fleet, dir, server); err != nil {
		return "", err
	}
	seen, err := vpn.Present(ctx, p.Machine)
	if err != nil {
		return "", err
	}
	var held []string
	for _, name := range names {
		if seen.Holds(name) {
			held = append(held, name)
		}
	}
	switch len(held) {
	case 0:
		return "", nil
	case 1:
		return held[0], nil
	}
	return "", fmt.Errorf("the VPN profiles of %s stand: name one by --server", values.List(held))
}
