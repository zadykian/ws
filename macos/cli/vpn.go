package cli

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os/signal"
	"path"
	"strings"
	"syscall"

	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/internal/ikewardinstall"
	"github.com/zadykian/ws/macos/roles/secrets"
	"github.com/zadykian/ws/macos/roles/vpn"
	"github.com/zadykian/ws/macos/values"
)

const vpnKeys = "WS_IKEWARD_DNS, WS_IKEWARD_DOMAINS and WS_IKEWARD_FLOORS"

func newVPNCmd(p enginecli.Env, server *string) *cobra.Command {
	return enginecli.Group("vpn", "the commands of macOS's own VPN client, the Mac's backup way to the VPN's networks",
		newVPNInstallCmd(p, server), newVPNOnCmd(p, server), newVPNOffCmd(p, server),
		newVPNStatusCmd(p, server), newVPNUninstallCmd(p, server))
}

func newVPNInstallCmd(p enginecli.Env, server *string) *cobra.Command {
	return &cobra.Command{
		Use:   "install",
		Short: "install the VPN's profile from the secrets of the server that holds the VPN's keys",
		Long: "It takes the server whose file holds " + vpnKeys + ", or the one --server names. The Nano asks " +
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
	s, err := vpnServer(p, server)
	if err != nil {
		return err
	}
	install := vpn.Install{M: p.Machine, Out: c.OutOrStdout(), In: c.InOrStdin(), TmpDir: p.Getenv("TMPDIR"),
		Network: vpn.Network{Name: s.Name, DNS: s.Conf.IkewardDNS, Domains: strings.Fields(s.Conf.IkewardDomains)}}
	// Before the Nano's touches, as the install refuses it too.
	if !path.IsAbs(install.TmpDir) {
		return errors.New("TMPDIR is not set to a directory of yours: run it in the Mac's Terminal, where macOS sets it")
	}
	return withServerProfile(c, p, s, func(in vpn.Secrets) error { return install.Run(c.Context(), in) })
}

// withServerProfile reads the VPN's keys from the secrets of s, a touch of the Nano for each
// input, and runs f on them while the secrets' clone stands.
func withServerProfile(c *cobra.Command, p enginecli.Env, s values.Server, f func(vpn.Secrets) error) error {
	ctx, m, home := c.Context(), p.Machine, p.Getenv("HOME")
	keyFile, err := secrets.KeyFile(p.Getenv)
	if err != nil {
		return err
	}
	if _, err := m.Stat(keyFile); errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("no fnox key file %s: run ws macos secrets init, then ws macos secrets add %s",
			keyFile, s.Name)
	} else if err != nil {
		return fmt.Errorf("cannot stat fnox's key file %s: %w", keyFile, err)
	}
	r, err := reachOf(s, "", 0)
	if err != nil {
		return err
	}
	clone, err := secrets.OpenTree(ctx, m, p.Getenv, keyFile)
	if err != nil {
		return err
	}
	defer clone.Close(ctx)
	hostname, err := clone.Hostname(ctx, home, s.Name, func(ctx context.Context) (string, error) {
		return hostnameOf(ctx, m, r)
	})
	if err != nil {
		return err
	}
	in, err := readVPNSecrets(ctx, clone, hostname)
	if err != nil {
		return err
	}
	return f(in)
}

// vpnServer returns the server that server names, or else the one whose file holds the VPN's
// keys, with its values. It refuses a server whose values are refused or hold no keys.
func vpnServer(p enginecli.Env, server string) (values.Server, error) {
	dir := values.ServersDir(p.Getenv, p.Pwd)
	fleet := values.ReadFleet(p.Machine, dir)
	name := server
	if name == "" {
		var held []string
		for _, s := range fleet.Servers {
			if s.Conf.IkewardDNS != "" {
				held = append(held, s.Name)
			}
		}
		switch len(held) {
		case 0:
			if err := fleet.Refusal(); err != nil {
				return values.Server{}, err
			}
			return values.Server{}, fmt.Errorf("no server's file holds %s: set them in the file of the server whose "+
				"secrets hold the profile, %s", vpnKeys, values.ServerPath(dir, "NAME"))
		case 1:
			name = held[0]
		default:
			return values.Server{}, fmt.Errorf("%s each hold %s: drop them from all but one",
				values.List(held), vpnKeys)
		}
	}
	if err := knownServer(fleet, dir, name); err != nil {
		return values.Server{}, err
	}
	conf, err := fleet.Load(name)
	if err != nil {
		return values.Server{}, err
	}
	if conf.IkewardDNS == "" {
		return values.Server{}, fmt.Errorf("%s holds no %s: set them there, or leave out --server",
			values.ServerPath(dir, name), vpnKeys)
	}
	s, _ := fleet.Server(name)
	return s, nil
}

// readVPNSecrets reads the VPN's keys under hostname, a touch of the Nano for each input. No value
// goes to an argument, a file or an error.
func readVPNSecrets(ctx context.Context, clone *secrets.Clone, hostname string) (vpn.Secrets, error) {
	var in [3][]byte
	for i, name := range []string{ikewardinstall.P12Var, ikewardinstall.SswanVar, ikewardinstall.PasswordVar} {
		v, err := clone.FnoxGet(ctx, hostname, name)
		if err != nil {
			return vpn.Secrets{}, err
		}
		in[i] = v
	}
	p12, err := ikewardinstall.DecodeP12(string(in[0]))
	if err != nil {
		return vpn.Secrets{}, fmt.Errorf("%w: set it again by fnox -P %s set %s --provider %s, from "+
			"base64 of the .p12", err, hostname, ikewardinstall.P12Var, secrets.ProfileProvider)
	}
	return vpn.Secrets{P12: p12, Sswan: in[1], Password: in[2]}, nil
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
