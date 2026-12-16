package cli

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/netip"
	"strings"
	"time"

	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/ubuntu/roles/caddy"
	"github.com/zadykian/ws/ubuntu/values"
)

// caddyWait bounds the check's one handshake.
const caddyWait = 10 * time.Second

// caddyAt is where the check asks Caddy, which listens on every address.
var caddyAt = netip.MustParseAddrPort("127.0.0.1:443")

// caddyChecker is the form of caddy.Check, which a test replaces to see what the command asks.
type caddyChecker func(ctx context.Context, zone string, server netip.AddrPort, now time.Time, wait time.Duration) []string

// newCaddyCmd returns ws ubuntu host caddy: the caddy role's commands.
func newCaddyCmd(p enginecli.Env) *cobra.Command {
	return enginecli.Group("caddy", "the caddy role's commands: Caddy's build, and the check of its certificate",
		procedure("build", "build Caddy with its DNS modules in place of the package's binary",
			"It builds the package's version of Caddy as "+caddy.Binary+", with the modules that ws pins, and "+
				"dpkg-divert keeps the package's own beside it. A binary that names these versions is kept, and a "+
				"failed build leaves the one in place. A bump of the package stops Caddy until a setup builds it.",
			func(context.Context, effect.Out) ([]resource.Resource, error) {
				return caddy.Build(p.Machine, hostSetup.dir()), nil
			}),
		caddyCheck(p, caddy.Check))
}

// caddyCheck returns ws ubuntu host caddy check, which the doctor's check caddy runs. A host with no
// token passes: the secrets task refuses an empty one, so no run under the secrets leaves it so.
func caddyCheck(p enginecli.Env, check caddyChecker) *cobra.Command {
	return &cobra.Command{
		Use:   "check",
		Short: "fail where Caddy serves no valid certificate of the host's zone",
		Long: "It asks Caddy on loopback for a name under HOST.DOMAIN, DOMAIN being WS_DOMAIN, and changes " +
			"nothing. It wants a certificate of *.HOST.DOMAIN with 10 days left, as Caddy renews it well before, and prints a " +
			"line for each fault. It exits 1 where any stands, and 0 where no DNS token is sealed, as Caddy is off then.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			h, err := values.LoadHost(p.Machine, hostVars)
			if err != nil {
				return err
			}
			host, err := hostName(p.Machine)
			if err != nil {
				return err
			}
			if _, err := p.Machine.RootAttrs(caddy.TokenPath); errors.Is(err, fs.ErrNotExist) {
				_, err := fmt.Fprintf(c.OutOrStdout(), "caddy: off, as no DNS token is sealed at %s: ws macos servers enroll brings it\n", caddy.TokenPath)
				return err
			} else if err != nil {
				return err
			}
			zone := host + "." + h.Domain.Name
			problems := check(c.Context(), zone, caddyAt, time.Now(), caddyWait)
			return verdict(c.OutOrStdout(), problems, "caddy: the host serves a certificate of *."+zone)
		},
	}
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
