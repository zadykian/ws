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

func newVPNCmd(p enginecli.Env) *cobra.Command {
	return enginecli.Group("vpn", "the commands of macOS's own VPN client, the Mac's backup way to the VPN's networks",
		newVPNInstallCmd(p), newVPNOnCmd(p), newVPNOffCmd(p), newVPNStatusCmd(p), newVPNUninstallCmd(p))
}

func newVPNInstallCmd(p enginecli.Env) *cobra.Command {
	return &cobra.Command{
		Use:   "install",
		Short: "install the VPN's profile from the shared secrets",
		Long: "The Nano asks its PIN and a touch for each of the five values it reads from the shared secrets, " +
			"which every host's VPN takes too. Then System Settings asks to approve the profile, with your " +
			"password and the one-time password that install prints. It refuses where /etc/ws/values.yml sets " +
			"WS_VPN: false.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			// A Ctrl-C or a SIGTERM ends the context, not ws, so that install still removes its file.
			ctx, stop := signal.NotifyContext(c.Context(), syscall.SIGINT, syscall.SIGTERM)
			defer stop()
			c.SetContext(ctx)
			return runVPNInstall(c, p)
		},
	}
}

func runVPNInstall(c *cobra.Command, p enginecli.Env) error {
	if p.Euid == 0 {
		return errors.New("run it as yourself, not root")
	}
	mac, err := values.LoadMac(p.Machine, values.MacFile)
	if err != nil {
		return err
	}
	if !mac.VPN {
		return fmt.Errorf("%s sets %s: false, so the Mac takes no VPN's profile: drop the line to install it",
			values.MacFile, values.VPNKey)
	}
	install := vpn.Install{M: p.Machine, Out: c.OutOrStdout(), In: c.InOrStdin(), TmpDir: p.Getenv("TMPDIR")}
	// Before the Nano's touches, as the install refuses it too.
	if !path.IsAbs(install.TmpDir) {
		return errors.New("TMPDIR is not set to a directory of yours: run it in the Mac's Terminal, where macOS sets it")
	}
	ctx := c.Context()
	keyFile, err := secrets.KeyFile(p.Getenv)
	if err != nil {
		return err
	}
	if _, err := p.Machine.Stat(keyFile); errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("no fnox key file %s: run ws macos secrets init", keyFile)
	} else if err != nil {
		return fmt.Errorf("cannot stat fnox's key file %s: %w", keyFile, err)
	}
	clone, err := secrets.OpenTree(ctx, p.Machine, p.Getenv, keyFile)
	if err != nil {
		return err
	}
	defer clone.Close(ctx)
	in, network, err := readVPN(ctx, clone)
	if err != nil {
		return err
	}
	install.Network = network
	return install.Run(ctx, in)
}

// readVPN reads the VPN's five values from the shared secrets, a touch of the Nano for each. No
// value goes to an argument, a file or an error.
func readVPN(ctx context.Context, clone *secrets.Clone) (vpn.Secrets, vpn.Network, error) {
	var in [5][]byte
	for i, name := range []string{ikewardinstall.P12Var, ikewardinstall.SswanVar, ikewardinstall.PasswordVar,
		ikewardinstall.DNSVar, ikewardinstall.DomainsVar} {
		v, err := clone.FnoxGet(ctx, name)
		if err != nil {
			return vpn.Secrets{}, vpn.Network{}, err
		}
		in[i] = v
	}
	p12, err := ikewardinstall.DecodeP12(string(in[0]))
	if err != nil {
		return vpn.Secrets{}, vpn.Network{}, fmt.Errorf("%w: set it again by fnox set %s --provider %s, from "+
			"base64 of the .p12", err, ikewardinstall.P12Var, secrets.SharedProvider)
	}
	return vpn.Secrets{P12: p12, Sswan: in[1], Password: in[2]},
		vpn.Network{DNS: strings.TrimSpace(string(in[3])), Domains: strings.Fields(string(in[4]))}, nil
}

func newVPNUninstallCmd(p enginecli.Env) *cobra.Command {
	return &cobra.Command{
		Use:   "uninstall",
		Short: "take the VPN's profile off the Mac",
		Long:  "It asks sudo where the profile stands, and changes nothing where none stands.",
		Args:  cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			if p.Euid == 0 {
				return errors.New("run it as yourself, not root")
			}
			removed, err := vpn.Uninstall(c.Context(), p.Machine)
			if err != nil {
				return err
			}
			if !removed {
				_, err := fmt.Fprintln(c.OutOrStdout(), noVPN+": uninstall changes nothing")
				return err
			}
			_, err = fmt.Fprintf(c.OutOrStdout(), "took %s off the Mac\n", vpn.Identifier)
			return err
		},
	}
}
