package host

import (
	"context"
	"regexp"
	"strings"
	"testing"

	"github.com/zadykian/ws/internal/e2e"
)

// mdnsGroup matches mDNS's IPv4 group.
var mdnsGroup = regexp.MustCompile(regexp.QuoteMeta("224.0.0.251"))

// avahi checks avahi once the bridge exists (ubuntu/roles/base/README.md#the-hosts-name): it
// answers on the uplink alone.
func avahi(t *testing.T) {
	t.Helper()
	routes, err := text(t.Context(), "ip", "-4", "route", "show", "default")
	e2e.Fatal(t, err)
	uplink := ""
	if fields := strings.Fields(strings.SplitN(routes, "\n", 2)[0]); len(fields) > 4 {
		uplink = fields[4]
	}
	e2e.Check(t, "avahi runs, is enabled and listens on mDNS's port", func(ctx context.Context) error {
		if err := e2e.Run(ctx, "systemctl", "is-active", "avahi-daemon").Exits(0); err != nil {
			return err
		}
		if err := e2e.Run(ctx, "systemctl", "is-enabled", "avahi-daemon").Exits(0); err != nil {
			return err
		}
		return holds(regexp.MustCompile(regexp.QuoteMeta("avahi-daemon")), "ss", "-Hlnup", "sport = :5353")(ctx)
	})
	e2e.Check(t, "avahi joins mDNS's group on the uplink", holds(mdnsGroup, "ip", "maddr", "show", "dev", uplink))
	e2e.Check(t, "avahi leaves the guests' bridge out of mDNS's group", lacks(mdnsGroup, "ip", "maddr", "show", "dev", "incusbr0"))
	e2e.Check(t, "ufw's stock rules pass UDP 5353 to mDNS's groups", func(context.Context) error {
		if err := fileHolds("/etc/ufw/before.rules", "-d 224.0.0.251 --dport 5353 -j ACCEPT"); err != nil {
			return err
		}
		return fileHolds("/etc/ufw/before6.rules", "-d ff02::fb --dport 5353 -j ACCEPT")
	})
}
