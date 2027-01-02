package host

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/zadykian/ws/internal/e2e"
)

// slot checks the host's slot after main's cloud-init (ubuntu/roles/incus/README.md#the-hosts-slot).
// Its last case asks what the tailnet reaches by the host's names.
func slot(t *testing.T) {
	t.Helper()
	e2e.Script(t, "the guest holds its address in the host's slot", func(t *testing.T) {
		e2e.Check(t, "main's NIC holds its address in slot 2, and no route",
			devices("main", "eth0", "ipv4.address", "10.99.16.10", "ipv4.routes", ""))
		e2e.Check(t, "main's eth0 holds that address alone", eth0Alone)
		e2e.Check(t, "Incus lets main send from its address alone", incusDrops("ip saddr != 10.99.16.10", "arp saddr ip != 10.99.16.10"))
		e2e.Check(t, "Incus drops main's IPv6", incusDrops("ether type ip6"))
		e2e.Check(t, "the host names main by its address in slot 2", func(ctx context.Context) error {
			host, err := os.ReadFile("/etc/hostname")
			if err != nil {
				return err
			}
			return holds(regexp.MustCompile(`^10\.99\.16\.10 `), "getent", "hosts", "main."+strings.TrimRight(string(host), "\n"))(ctx)
		})
		e2e.Script(t, "Caddy serves main's port to the tailnet alone", caddyCases)
		e2e.Check(t, "8 nothing listens beyond SSH, Tailscale, Caddy and avahi", noExposure)
	})
}

// eth0Alone holds where main's eth0 holds 10.99.16.10/21 as its one IPv4 address.
func eth0Alone(ctx context.Context) error {
	listed, err := text(ctx, inMain("ip", "-4", "-o", "addr", "show", "dev", "eth0")...)
	if err != nil {
		return err
	}
	var addrs []string
	for line := range strings.Lines(listed) {
		if fields := strings.Fields(line); len(fields) > 3 {
			addrs = append(addrs, fields[3])
		} else {
			addrs = append(addrs, "")
		}
	}
	return e2e.Equal(strings.Join(addrs, "\n"), "10.99.16.10/21")
}

// incusDrops is a case that holds where the chain of main's frames drops by each match. nft prints
// a rule with no ether type that its match implies.
func incusDrops(rules ...string) func(context.Context) error {
	return func(ctx context.Context) error {
		chain, err := text(ctx, "nft", "list", "chain", "bridge", "incus", "in.main.eth0")
		if err != nil {
			return err
		}
		for _, rule := range rules {
			if want := `iifname "ws-main" ` + rule + " drop"; !strings.Contains(chain, want) {
				return fmt.Errorf("the chain in.main.eth0 holds no %q", want)
			}
		}
		return nil
	}
}
