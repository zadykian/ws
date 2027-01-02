package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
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

// caddyWait bounds the certificate's handshake, and recordWait the record's one lookup. Each stays
// under the timeout of its doctor's check.
const (
	caddyWait  = 10 * time.Second
	recordWait = 5 * time.Second
)

// caddyAt is where the certificate's check asks Caddy, which listens on every address.
var caddyAt = netip.MustParseAddrPort("127.0.0.1:444")

// caddyChecker is the form of caddy.Check, which a test replaces to see what the command asks.
type caddyChecker func(ctx context.Context, zone string, server netip.AddrPort, now time.Time, wait time.Duration) []string

// recordChecker is the form of caddy.CheckRecord, which a test replaces likewise.
type recordChecker func(ctx context.Context, r *net.Resolver, zone string, at netip.Addr, wait time.Duration) []string

// newCaddyCmd returns ws ubuntu host caddy: the caddy role's commands.
func newCaddyCmd(p enginecli.Env) *cobra.Command {
	return enginecli.Group("caddy", "the caddy role's commands: Caddy's build, and the checks of its certificate and its record",
		procedure("build", "build Caddy with its DNS modules in place of the package's binary",
			"It builds the package's version of Caddy as "+caddy.Binary+", with the modules that ws pins, and "+
				"dpkg-divert keeps the package's own beside it. A binary that names these versions is kept, and a "+
				"failed build leaves the one in place. A bump of the package stops Caddy until a setup builds it.",
			func(context.Context, effect.Out) ([]resource.Resource, error) {
				return caddy.Build(p.Machine, hostSetup.dir()), nil
			}),
		caddyCertificate(p, caddy.Check), caddyRecord(p, caddy.CheckRecord))
}

// caddyCertificate returns ws ubuntu host caddy certificate, which the doctor's check
// caddy-certificate runs. It asks no resolver, so a fault of DNS hides none of the certificate's.
func caddyCertificate(p enginecli.Env, check caddyChecker) *cobra.Command {
	return caddyCheck(p, "certificate", "fail where Caddy serves no valid certificate of the host's zone",
		"It asks Caddy on loopback for a name under HOST.DOMAIN, DOMAIN being WS_DOMAIN, and wants a certificate of "+
			"*.HOST.DOMAIN with 10 days left.",
		func(ctx context.Context, w io.Writer, zone string) error {
			return verdict(w, check(ctx, zone, caddyAt, time.Now(), caddyWait), "caddy: the host serves a certificate of *."+zone)
		})
}

// caddyRecord returns ws ubuntu host caddy record, which the doctor's check caddy-record runs.
func caddyRecord(p enginecli.Env, check recordChecker) *cobra.Command {
	return caddyCheck(p, "record", "fail where the public record of the host's zone is missing or wrong",
		"It asks the host's resolver for a name under HOST.DOMAIN, DOMAIN being WS_DOMAIN, and wants tailscale0's IPv4 "+
			"address. It passes where tailscale0 holds none, as Caddy writes no record then.",
		func(ctx context.Context, w io.Writer, zone string) error {
			at, err := caddy.TailnetAddr(ctx, p.Machine)
			if err != nil {
				return err
			}
			if !at.IsValid() {
				return verdict(w, nil, "caddy: the host has no record of *."+zone+", as tailscale0 holds no IPv4 address")
			}
			return verdict(w, check(ctx, net.DefaultResolver, zone, at, recordWait), "caddy: the record of *."+zone+" gives "+at.String())
		})
}

// caddyCheck returns a check of the host's zone, which ask makes. A host with no token passes: the
// secrets task refuses an empty one, so no run under the secrets leaves it so.
func caddyCheck(p enginecli.Env, use, short, long string, ask func(ctx context.Context, w io.Writer, zone string) error) *cobra.Command {
	return &cobra.Command{
		Use:   use,
		Short: short,
		Long:  long + " It prints a line for each fault and exits 1, or 0 with no DNS token sealed, as Caddy is off then.",
		Args:  cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			if p.Euid != 0 {
				return errors.New("run it as root")
			}
			h, err := values.LoadHost(p.Machine, hostVars)
			if err != nil {
				return err
			}
			host, err := hostName(p.Machine)
			if err != nil {
				return err
			}
			if _, err := p.Machine.RootAttrs(caddy.TokenPath); errors.Is(err, fs.ErrNotExist) {
				_, err := fmt.Fprintf(c.OutOrStdout(), "caddy: off, as no DNS token is sealed at %s: on the Mac, ws macos servers enroll NAME brings it\n", caddy.TokenPath)
				return err
			} else if err != nil {
				return err
			}
			return ask(c.Context(), c.OutOrStdout(), host+"."+h.Domain.Name)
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
