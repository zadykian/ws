// Package daemon is ws's git proxy of a guest's calls to GitHub and git's servers: ws ubuntu host
// git-proxy serve. It adds the host's tokens to a guest's call, and passes each call it routes.
package daemon

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"slices"
	"strconv"
	"time"

	"github.com/zadykian/ws/ubuntu/values"
)

// ErrDenied is what a dial to no address but denied ones wraps.
var ErrDenied = errors.New("a loopback or private address, which the git proxy never dials")

// Denied are the ranges that the git proxy never dials, as its unit's IPAddressDeny= lists them.
// They are values.PrivateRanges, loopback and this network, and IPv6's private, link-local and
// multicast ranges. Each IPv4 range counts again as NAT64 embeds it under nat64.
//
// The IPv4-compatible and 6to4 ranges go whole, as both are deprecated and GitHub uses neither.
// A NAT64 range goes by its embedded ranges alone, so that a host behind NAT64 still reaches
// GitHub, whose names have IPv4 addresses alone. A network's own NAT64 prefix is unknown here.
var Denied = func() []netip.Prefix {
	var v4 []netip.Prefix
	for _, r := range append(slices.Clone(values.PrivateRanges), "0.0.0.0/8", "127.0.0.0/8") {
		v4 = append(v4, netip.MustParsePrefix(r))
	}
	all := slices.Clone(v4)
	for _, r := range []string{"::/96", "::1/128", "fc00::/7", "fe80::/10", "ff00::/8", "2002::/16"} {
		all = append(all, netip.MustParsePrefix(r))
	}
	for _, n := range nat64 {
		for _, r := range v4 {
			b, a := n.Addr().As16(), r.Addr().As4()
			copy(b[12:], a[:])
			all = append(all, netip.PrefixFrom(netip.AddrFrom16(b), n.Bits()+r.Bits()))
		}
	}
	return all
}()

// nat64 are NAT64's well-known prefix and its local-use one in the /96 form, under which RFC 6052
// puts an IPv4 address in the last 32 bits.
var nat64 = []netip.Prefix{netip.MustParsePrefix("64:ff9b::/96"), netip.MustParsePrefix("64:ff9b:1::/96")}

// Dialer dials an upstream's address by the addresses its name resolves to, less the denied ones.
// It dials the address it checked, so no second lookup can turn it to another.
type Dialer struct {
	// Resolve gives a name's addresses.
	Resolve func(ctx context.Context, host string) ([]netip.Addr, error)
	// Dial dials one address, as IP:PORT.
	Dial func(ctx context.Context, network, address string) (net.Conn, error)
	// Allow are ranges dialed though Denied holds them: the VPN's floors, for a server behind it.
	// Loopback and the unspecified address stay denied.
	Allow []netip.Prefix
}

// NewDialer returns the Dialer of a real run: Go's resolver and dialer, which systemd's
// IPAddressDeny= binds too.
func NewDialer(allow []netip.Prefix) Dialer {
	d := &net.Dialer{Timeout: 30 * time.Second}
	return Dialer{Resolve: func(ctx context.Context, host string) ([]netip.Addr, error) {
		return net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	}, Dial: d.DialContext, Allow: allow}
}

// DialContext dials address, HOST:PORT, at the first of its addresses that the git proxy may dial.
func (d Dialer) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	if _, err := strconv.ParseUint(port, 10, 16); err != nil {
		return nil, fmt.Errorf("%s: the port %q", address, port)
	}
	addrs := []netip.Addr{}
	if a, err := netip.ParseAddr(host); err == nil {
		addrs = append(addrs, a)
	} else if addrs, err = d.Resolve(ctx, host); err != nil {
		return nil, err
	}
	var last error
	for _, a := range addrs {
		if d.Refused(a) {
			continue
		}
		c, err := d.Dial(ctx, network, net.JoinHostPort(a.Unmap().WithZone("").String(), port))
		if err == nil {
			return c, nil
		}
		last = err
	}
	if last != nil {
		return nil, last
	}
	return nil, fmt.Errorf("%s resolves to %w", host, ErrDenied)
}

// Refused reports whether the git proxy never dials a: an IPv4 address mapped in IPv6 counts as
// itself.
func (d Dialer) Refused(a netip.Addr) bool {
	a = a.Unmap().WithZone("")
	if !a.IsValid() || a.IsLoopback() || a.IsUnspecified() {
		return true
	}
	if slices.ContainsFunc(d.Allow, func(p netip.Prefix) bool { return p.Contains(a) }) {
		return false
	}
	return a.IsPrivate() || a.IsLinkLocalUnicast() || a.IsMulticast() ||
		slices.ContainsFunc(Denied, func(p netip.Prefix) bool { return p.Contains(a) })
}
