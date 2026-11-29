package cli

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os/signal"
	"strings"
	"syscall"

	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/internal/ikewardinstall"
	"github.com/zadykian/ws/macos/roles/ikeward"
	"github.com/zadykian/ws/macos/roles/secrets"
	"github.com/zadykian/ws/macos/values"
)

// ikewardKeys names the server's keys that hold ikeward's networks, as a refusal names them.
const ikewardKeys = "WS_IKEWARD_DNS, WS_IKEWARD_DOMAINS and WS_IKEWARD_FLOORS"

// newIkewardCmd returns ws macos ikeward, the commands of the VPN's second way to its networks.
func newIkewardCmd(p enginecli.Env, server *string) *cobra.Command {
	return enginecli.Group("ikeward", "the commands of ikeward, the VPN's second way to its networks",
		newIkewardInstallCmd(p, server), newIkewardOnCmd(p, server), newIkewardOffCmd(p),
		newIkewardStatusCmd(p, server), newIkewardUninstallCmd(p))
}

// newIkewardInstallCmd returns ws macos ikeward install.
func newIkewardInstallCmd(p enginecli.Env, server *string) *cobra.Command {
	var dryRun bool
	c := &cobra.Command{
		Use:   "install",
		Short: "install ikeward's profile from the secrets of the server that holds ikeward's keys",
		Long: "It takes the server whose file holds " + ikewardKeys + ", or the one --server names. It refuses " +
			"where " + ikewardinstall.Binary + " or strongSwan's " + ikeward.Swanctl + " is missing, and names ws " +
			"macos setup, which installs them. Where " +
			ikeward.ConfDir + " holds a profile, it runs sudo " + ikewardinstall.Binary + " status, and refuses " +
			"unless the VPN is off and no tunnel daemon yields: run ws macos ikeward off, then install, then on. In a temporary " +
			"clone of the secrets repository, it reads that server's " + ikewardinstall.P12Var + ", " +
			ikewardinstall.SswanVar + " and " + ikewardinstall.PasswordVar + " by fnox get, under its hostname: " +
			"three touches of the Nano, which asks its PIN and a touch for each. As root, it makes " + ikeward.RunDir + " anew, " +
			"0700, and writes the .p12 and the .sswan there, named by the server's name on the Mac. It runs " +
			ikewardinstall.Binary + " install with the keys' --dns, --domain and --floor, and the password on its " +
			"standard input alone. It removes the directory whatever install returns. --dry-run refuses a missing " +
			"tool too, as it reads the secrets, but asks no status, and reaches ikeward's install alone, which " +
			"then changes nothing.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			// A Ctrl-C or a SIGTERM ends the context, not ws, so that install still removes its files.
			ctx, stop := signal.NotifyContext(c.Context(), syscall.SIGINT, syscall.SIGTERM)
			defer stop()
			c.SetContext(ctx)
			return runIkewardInstall(c, p, *server, dryRun)
		},
	}
	c.Flags().BoolVar(&dryRun, "dry-run", false, "have ikeward's install change nothing; ws still decrypts, asks sudo "+
		"and writes the files")
	return c
}

// runIkewardInstall installs the profile of the server that holds ikeward's keys.
func runIkewardInstall(c *cobra.Command, p enginecli.Env, server string, dryRun bool) error {
	if p.Euid == 0 {
		return errors.New("run it as yourself, not root: the Nano, fnox's key file and gh's login are yours, " +
			"and it asks sudo where it needs root")
	}
	ctx, m, home := c.Context(), p.Machine, p.Getenv("HOME")
	s, err := ikewardServer(p, server)
	if err != nil {
		return err
	}
	install := ikeward.Install{M: m, Out: c.OutOrStdout(), Name: s.Name, DNS: s.Conf.IkewardDNS,
		Domains: strings.Fields(s.Conf.IkewardDomains), Floors: strings.Fields(s.Conf.IkewardFloors),
		DryRun: dryRun}
	if err := install.Ready(ctx); err != nil {
		return err
	}
	keyFile, err := secrets.KeyFile(p.Getenv)
	if err != nil {
		return err
	}
	if _, err := m.Stat(keyFile); errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("no fnox key file %s: run ws macos secrets init first, which keeps the Nano's stub there, "+
			"and ws macos secrets add %s", keyFile, s.Name)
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
	profile, err := readProfile(ctx, clone, hostname)
	if err != nil {
		return err
	}
	return install.Run(ctx, profile)
}

// ikewardServer returns the server that server names, or else the one whose file holds ikeward's
// keys, with its values. It refuses a server whose values are refused or hold no keys.
func ikewardServer(p enginecli.Env, server string) (values.Server, error) {
	mac := values.Path(p.Getenv, p.Pwd)
	fleet := values.ReadFleet(p.Machine, mac)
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
				"secrets hold the profile, %s", ikewardKeys, values.ServerPath(mac, "NAME"))
		case 1:
			name = held[0]
		default:
			return values.Server{}, fmt.Errorf("%s each hold %s, which one server alone may: drop them from all "+
				"but one", values.List(held), ikewardKeys)
		}
	}
	if err := knownServer(fleet, mac, name); err != nil {
		return values.Server{}, err
	}
	conf, err := fleet.Load(name)
	if err != nil {
		return values.Server{}, err
	}
	if conf.IkewardDNS == "" {
		return values.Server{}, fmt.Errorf("%s holds no %s: set them there, or leave --server out to take the "+
			"server that holds them", values.ServerPath(mac, name), ikewardKeys)
	}
	s, _ := fleet.Server(name)
	return s, nil
}

// readProfile reads the profile's three inputs under hostname, each by a touch of the Nano, and
// decodes the .p12. Each value stays in memory: none goes to an argument, a file or an error.
func readProfile(ctx context.Context, clone *secrets.Clone, hostname string) (ikeward.Profile, error) {
	var in [3][]byte
	for i, name := range []string{ikewardinstall.P12Var, ikewardinstall.SswanVar, ikewardinstall.PasswordVar} {
		v, err := clone.FnoxGet(ctx, hostname, name)
		if err != nil {
			return ikeward.Profile{}, err
		}
		in[i] = v
	}
	p12, err := ikewardinstall.DecodeP12(string(in[0]))
	if err != nil {
		return ikeward.Profile{}, fmt.Errorf("%w: set it again by fnox -P %s set %s --provider %s, from "+
			"base64 of the .p12", err, hostname, ikewardinstall.P12Var, secrets.ProfileProvider)
	}
	return ikeward.Profile{P12: p12, Sswan: in[1], Password: in[2]}, nil
}
