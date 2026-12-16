package cli

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/ubuntu/roles/caddy"
)

// newCaddyCmd returns ws ubuntu host caddy: the caddy role's commands.
func newCaddyCmd(p enginecli.Env, u effect.Units) *cobra.Command {
	return enginecli.Group("caddy", "the caddy role's commands: Caddy's build, and the host's root, which it signs its sites under",
		procedure("build", "build Caddy with its DNS modules in place of the package's binary",
			"It builds the package's version of Caddy as "+caddy.Binary+", with the modules that ws pins, and "+
				"dpkg-divert keeps the package's own beside it. A binary that names these versions is kept, and a "+
				"failed build leaves the one in place. A bump of the package stops Caddy until a setup builds it.",
			func(context.Context, effect.Out) ([]resource.Resource, error) {
				return caddy.Build(p.Machine, hostSetup.dir()), nil
			}),
		procedure("root", "make the host's root for HOST.internal once, its key sealed",
			"It makes a P-256 root for HOST.internal alone, HOST being /etc/hostname, as "+caddy.CertPath+
				", and seals its key by systemd-creds. A root that stands is kept, and a lone "+
				"key, which a run cut short leaves, replaced. One of another name, whose key does not open or is gone, "+
				"fails, as its reset is the runbook's.",
			func(context.Context, effect.Out) ([]resource.Resource, error) {
				host, err := hostName(p.Machine)
				if err != nil {
					return nil, err
				}
				return caddy.Root(p.Machine, u, host)
			}))
}

// hostName reads the host's name, which names its zone HOST.internal.
func hostName(m effect.Machine) (string, error) {
	data, err := m.ReadFile("/etc/hostname")
	if err != nil {
		return "", err
	}
	host := strings.TrimSpace(string(data))
	if host == "" {
		return "", errors.New("/etc/hostname is empty: set the host's name with hostnamectl")
	}
	return host, nil
}

// newCACmd returns ws ubuntu host ca, which prints the host's root as a profile to install.
func newCACmd(p enginecli.Env) *cobra.Command {
	return &cobra.Command{
		Use:   "ca",
		Short: "print the host's root as a .mobileconfig profile for the Mac and the iPad",
		Long: "It prints a profile whose one payload is the root of " + caddy.CertPath + ", and changes nothing. " +
			"A device that installs and trusts it trusts the host's sites under HOST.internal, and no other name. " +
			"The runbook gives the steps, on the Mac and on the iPad.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			cert, err := caddy.Read(p.Machine)
			if errors.Is(err, fs.ErrNotExist) {
				return fmt.Errorf("%s is missing: ws ubuntu host setup makes it", caddy.CertPath)
			}
			if err != nil {
				return err
			}
			data, err := caddy.Profile(cert)
			if err != nil {
				return err
			}
			_, err = c.OutOrStdout().Write(data)
			return err
		},
	}
}
