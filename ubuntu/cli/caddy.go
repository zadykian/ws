package cli

import (
	"context"
	"errors"
	"strings"

	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/ubuntu/roles/caddy"
)

// newCaddyCmd returns ws ubuntu host caddy: the caddy role's commands.
func newCaddyCmd(p enginecli.Env) *cobra.Command {
	return enginecli.Group("caddy", "the caddy role's command, which builds Caddy",
		procedure("build", "build Caddy with its DNS modules in place of the package's binary",
			"It builds the package's version of Caddy as "+caddy.Binary+", with the modules that ws pins, and "+
				"dpkg-divert keeps the package's own beside it. A binary that names these versions is kept, and a "+
				"failed build leaves the one in place. A bump of the package stops Caddy until a setup builds it.",
			func(context.Context, effect.Out) ([]resource.Resource, error) {
				return caddy.Build(p.Machine, hostSetup.dir()), nil
			}))
}

// hostName reads the host's name, which is the first label of its zone.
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
