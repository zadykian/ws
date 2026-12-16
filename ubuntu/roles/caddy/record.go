package caddy

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"time"

	"github.com/zadykian/ws/engine/core/effect"
)

// tailnetLink is the interface whose address the Caddyfile's dynamic_dns writes to the record.
const tailnetLink = "tailscale0"

// TailnetAddr returns the IPv4 address of tailscale0, or the zero Addr where the host is on no
// tailnet: the interface is missing, or holds none.
func TailnetAddr(ctx context.Context, m effect.Machine) (netip.Addr, error) {
	out, err := m.Run(ctx, "ip", "-j", "-4", "address", "show")
	if err != nil {
		return netip.Addr{}, fmt.Errorf("ip -j -4 address show: %w", err)
	}
	var links []struct {
		Name  string `json:"ifname"`
		Addrs []struct {
			Local netip.Addr `json:"local"`
		} `json:"addr_info"`
	}
	if err := json.Unmarshal(out, &links); err != nil {
		return netip.Addr{}, fmt.Errorf("ip -j -4 address show: its output is no JSON of the links: %w", err)
	}
	for _, l := range links {
		if l.Name == tailnetLink && len(l.Addrs) > 0 {
			return l.Addrs[0].Local, nil
		}
	}
	return netip.Addr{}, nil
}

// CheckRecord asks r for a name under zone, within wait, and wants at alone, as the host's public
// record gives it. It returns a line for a fault, with the cure: a restart has Caddy write the
// record, but Cloudflare's module writes none over two. A resolver that drops private addresses
// answers as where there is no record, so that line names both causes.
func CheckRecord(ctx context.Context, r *net.Resolver, zone string, at netip.Addr, wait time.Duration) []string {
	ctx, cancel := context.WithTimeout(ctx, wait)
	defer cancel()
	got, err := r.LookupNetIP(ctx, "ip4", Probe+"."+zone+".")
	var dnsErr *net.DNSError
	switch {
	case errors.As(err, &dnsErr) && dnsErr.IsNotFound:
		return []string{fmt.Sprintf("the host's resolver finds no record *.%s, wanted at %s: a restart of "+
			"Caddy writes it, but a resolver that drops private addresses from answers hides it", zone, at)}
	case err != nil:
		return []string{fmt.Sprintf("the host's resolver gave no answer for the record *.%s: %v", zone, err)}
	case len(got) > 1:
		return []string{fmt.Sprintf("the record *.%s gives %s, not %s alone: delete the others at Cloudflare", zone, got, at)}
	case got[0] != at:
		return []string{fmt.Sprintf("the record *.%s gives %s, not %s: a restart of Caddy writes it again", zone, got[0], at)}
	}
	return nil
}
