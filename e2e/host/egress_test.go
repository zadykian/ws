package host

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/internal/e2e"
)

// mainAt is main's address in the host's slot.
const mainAt = "10.99.16.10"

// egress checks what main may reach after its cloud-init: the internet, but not the host or Azure's
// services. A probe that must fail is paired with one that opens, as a drop proves nothing where
// nothing listens (ubuntu/roles/incus/README.md#the-bridges-filters). This runner's VPN is off, so
// ws-egress leaves no floor out of its drop, and ws_guest_out holds no floor to guard.
func egress(t *testing.T) {
	t.Helper()
	e2e.Script(t, "main reaches the internet alone", func(t *testing.T) {
		e2e.Check(t, "the guest's NIC holds both ACLs and drops the rest both ways", devices("main", "eth0",
			"security.acls", "ws-egress,ws-ingress", "security.acls.default.egress.action", "drop",
			"security.acls.default.ingress.action", "drop"))
		e2e.Check(t, "the ingress ACL lets the tailnet in, and no peer", noPeer)
		e2e.Check(t, "ws-egress drops 10.0.0.0/8 whole, as this runner's VPN is off", holds(
			regexp.MustCompile(regexp.QuoteMeta("10.0.0.0/8")), "incus", "network", "acl", "show", "ws-egress"))
		// The chain would accept a frame in a VLAN tag by its port alone, as no rule reads its source.
		e2e.Check(t, "Incus accepts none of main's frames by its port alone", lacks(
			regexp.MustCompile(`^\s*iifname "ws-main" accept$`), "nft", "list", "chain", "bridge", "incus", "in.main.eth0"))
		e2e.Check(t, "ws_guest_out names no ikeward0, as this runner's VPN is off", lacks(
			regexp.MustCompile(regexp.QuoteMeta("ikeward0")), "nft", "list", "chain", "ip", "ws_guest_out", "forward"))
		// main reaches the internet on the port that the drop below takes, and the host's sshd listens.
		addr := hostAddr(t.Context())
		shown := addr
		if shown == "" {
			shown = "none"
		}
		fmt.Println("the host's address: " + shown)
		e2e.Check(t, "main opens github.com on 22 and on 443", func(ctx context.Context) error {
			if err := opens(ctx, "main", "github.com", "22"); err != nil {
				return err
			}
			return opens(ctx, "main", "github.com", "443")
		})
		e2e.Check(t, "the host opens its own address on 22", func(ctx context.Context) error {
			return opens(ctx, "host", addr, "22")
		})
		e2e.Check(t, "main cannot open the host's address on 22", func(ctx context.Context) error {
			return shut(ctx, "main", addr, "22")
		})
		// The ingress ACL's allow of the host's bridge address.
		e2e.Check(t, "the host opens main's address on 22", func(ctx context.Context) error {
			return opens(ctx, "host", mainAt, "22")
		})
		outside(t, "169.254.169.254", "main cannot open Azure's metadata service, which the host opens",
			"the host opens Azure's metadata service, so that main's drop of it is tried")
		outside(t, "168.63.129.16", "main cannot open Azure's platform address, which the host opens",
			"the host opens Azure's platform address, so that main's drop of it is tried")
	})
}

// sourced matches a source of the slots' range in an ACL, to the end of its line.
var sourced = regexp.MustCompile(`source: 10\.99\..*`)

// noPeer holds where the ingress ACL lets in the tailnet and, of the slots' range, the host's bridge
// address alone.
func noPeer(ctx context.Context) error {
	acl, err := text(ctx, "incus", "network", "acl", "show", "ws-ingress")
	if err != nil {
		return err
	}
	if !strings.Contains(acl, "100.64.0.0/10") {
		return errors.New("the ACL ws-ingress names no 100.64.0.0/10")
	}
	sources := sourced.FindAllString(acl, -1)
	slices.Sort(sources)
	return e2e.Equal(strings.Join(slices.Compact(sources), "\n"), "source: 10.99.16.1")
}

// hostAddr gives the host's address on its route to the internet, or "" where it has none.
func hostAddr(ctx context.Context) string {
	route, err := text(ctx, "ip", "-4", "-o", "route", "get", "1.1.1.1")
	if err != nil {
		return ""
	}
	var addrs []string
	for line := range strings.Lines(route) {
		fields := strings.Fields(line)
		for i := 0; i+1 < len(fields); i++ {
			if fields[i] == "src" {
				addrs = append(addrs, fields[i+1])
			}
		}
	}
	return strings.Join(addrs, "\n")
}

// opening gives the arguments that open a TCP connection to addr's port in 5 seconds, from the host
// or from the instance where.
func opening(where, addr, port string) []string {
	args := []string{"timeout", "5", "bash", "-c", "exec 3<>/dev/tcp/" + addr + "/" + port}
	if where == "host" {
		return args
	}
	return append([]string{"incus", "exec", where, "--"}, args...)
}

// opens holds where the connection from where opens.
func opens(ctx context.Context, where, addr, port string) error {
	return e2e.Run(ctx, opening(where, addr, port)...).Exits(0)
}

// shut holds where the connection from where does not open.
func shut(ctx context.Context, where, addr, port string) error {
	return e2e.Run(ctx, opening(where, addr, port)...).Refused()
}

// outside checks that main cannot open Azure's service at addr's port 80, which the host opens. Where
// the host cannot either, main's probe proves nothing, and the case warns as a try.
func outside(t *testing.T, addr, name, try string) {
	t.Helper()
	if err := opens(t.Context(), "host", addr, "80"); err != nil {
		e2e.Try(t, try, func(context.Context) error { return err })
		return
	}
	e2e.Check(t, name, func(ctx context.Context) error { return shut(ctx, "main", addr, "80") })
}
