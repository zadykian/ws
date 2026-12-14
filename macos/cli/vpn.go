package cli

import (
	"errors"
	"fmt"
	"os/signal"
	"path"
	"strings"
	"syscall"

	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/macos/roles/ikeward"
	"github.com/zadykian/ws/macos/roles/vpn"
	"github.com/zadykian/ws/macos/values"
)

func newVPNCmd(p enginecli.Env, server *string) *cobra.Command {
	return enginecli.Group("vpn", "the commands of macOS's own VPN client, the Mac's backup way to the VPN's networks",
		newVPNInstallCmd(p, server), newVPNOnCmd(p, server), newVPNOffCmd(p, server),
		newVPNStatusCmd(p, server), newVPNUninstallCmd(p, server))
}

func newVPNInstallCmd(p enginecli.Env, server *string) *cobra.Command {
	return &cobra.Command{
		Use:   "install",
		Short: "install the VPN's profile from the secrets of the server that holds the VPN's keys",
		Long: "It takes the server whose file holds " + ikewardKeys + ", or the one --server names. The Nano asks " +
			"its PIN and a touch for each of the three keys it reads from the secrets. Then System Settings " +
			"asks to approve the profile, with your password and the one-time password that install prints.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			// A Ctrl-C or a SIGTERM ends the context, not ws, so that install still removes its file.
			ctx, stop := signal.NotifyContext(c.Context(), syscall.SIGINT, syscall.SIGTERM)
			defer stop()
			c.SetContext(ctx)
			return runVPNInstall(c, p, *server)
		},
	}
}

func runVPNInstall(c *cobra.Command, p enginecli.Env, server string) error {
	if p.Euid == 0 {
		return errors.New("run it as yourself, not root")
	}
	s, err := ikewardServer(p, server)
	if err != nil {
		return err
	}
	install := vpn.Install{M: p.Machine, Out: c.OutOrStdout(), In: c.InOrStdin(), TmpDir: p.Getenv("TMPDIR"),
		Network: vpn.Network{Name: s.Name, DNS: s.Conf.IkewardDNS, Domains: strings.Fields(s.Conf.IkewardDomains)}}
	// Before the Nano's touches, as the install refuses it too.
	if !path.IsAbs(install.TmpDir) {
		return errors.New("TMPDIR is not set to a directory of yours: run it in the Mac's Terminal, where macOS sets it")
	}
	return withServerProfile(c, p, s, func(profile ikeward.Profile) error {
		return install.Run(c.Context(), vpn.Secrets{P12: profile.P12, Password: profile.Password, Sswan: profile.Sswan})
	})
}

func newVPNUninstallCmd(p enginecli.Env, server *string) *cobra.Command {
	return &cobra.Command{
		Use:   "uninstall",
		Short: "take the VPN's profile off the Mac",
		Long: "It takes the profile of the server that --server names, or else of each server, where one stands. " +
			"It asks sudo where it takes one, and changes nothing where none stands.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			return runVPNUninstall(c, p, *server)
		},
	}
}

func runVPNUninstall(c *cobra.Command, p enginecli.Env, server string) error {
	if p.Euid == 0 {
		return errors.New("run it as yourself, not root")
	}
	dir := values.ServersDir(p.Getenv, p.Pwd)
	fleet := values.ReadFleet(p.Machine, dir)
	names := []string{server}
	if server == "" {
		if fleet.NamesErr != nil {
			return fleet.NamesErr
		}
		names = fleet.Names()
	} else if err := knownServer(fleet, dir, server); err != nil {
		return err
	}
	took := false
	for _, name := range names {
		again := "ws macos vpn uninstall --server " + name
		removed, err := vpn.Uninstall(c.Context(), p.Machine, name, again)
		if err != nil {
			return err
		}
		if removed {
			took = true
			if _, err := fmt.Fprintf(c.OutOrStdout(), "took %s off the Mac\n", vpn.Identifier(name)); err != nil {
				return err
			}
		}
	}
	if !took {
		_, err := fmt.Fprintln(c.OutOrStdout(), "no VPN profile of ws stands: uninstall changes nothing")
		return err
	}
	return nil
}
