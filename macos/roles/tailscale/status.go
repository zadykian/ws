package tailscale

import (
	"context"
	"net/netip"
	"slices"
	"strings"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/macos/internal/tscli"
)

// HostTag is the tag that the policy gives each ws host, and that a node needs to count as one.
const HostTag = "tag:ws-host"

// Link is the path from the Mac to a host's node.
type Link int

// The links, from the one that carries nothing to the one that carries most.
const (
	Offline Link = iota
	Relayed
	Direct
)

// String names the link as ws macos servers prints it.
func (l Link) String() string {
	return [...]string{"offline", "relayed", "direct"}[l]
}

// Node is a ws host's node on the tailnet: its address, and the link to it.
type Node struct {
	Addr netip.Addr
	Link Link
}

// Status is the tailnet's nodes as the app lists them. It holds none where the app cannot say: it
// is missing, logged out or off. ws then reaches a host by its fallback alone.
type Status struct{ peers []tscli.Peer }

// Read runs status --json as the user. Any failure leaves the Status empty and stops nothing,
// as a Mac with no login must still set up, and CI holds no tailnet.
func Read(ctx context.Context, m effect.Machine) Status {
	s, err := tscli.Status(ctx, m)
	if err != nil {
		return Status{}
	}
	peers := make([]tscli.Peer, 0, len(s.Peer))
	for _, p := range s.Peer {
		peers = append(peers, p)
	}
	return Status{peers}
}

// Host returns the node of the ws host called name, whose hostname is that name in any case and
// whose tags hold [HostTag]. A member's own device of that name is so none. Of two such nodes it
// takes the online one, else the lower address. The text of ssh's file so stays while the host
// sleeps. Its address is its first IPv4 one.
func (s Status) Host(name string) (Node, bool) {
	var found []Node
	for _, p := range s.peers {
		if !strings.EqualFold(p.HostName, name) || !slices.Contains(p.Tags, HostTag) {
			continue
		}
		if addr, ok := firstIPv4(p.TailscaleIPs); ok {
			found = append(found, Node{addr, linkOf(p)})
		}
	}
	if len(found) == 0 {
		return Node{}, false
	}
	return slices.MinFunc(found, func(a, b Node) int {
		if (a.Link == Offline) != (b.Link == Offline) {
			if a.Link == Offline {
				return 1
			}
			return -1
		}
		return a.Addr.Compare(b.Addr)
	}), true
}

// firstIPv4 returns the first of ips that is an IPv4 address.
func firstIPv4(ips []string) (netip.Addr, bool) {
	for _, s := range ips {
		if a, err := netip.ParseAddr(s); err == nil && a.Is4() {
			return a, true
		}
	}
	return netip.Addr{}, false
}

// linkOf is the link to p: a direct path only where the app sends by one now. A peer that has had
// no packet yet has none, and its first go by the relay.
func linkOf(p tscli.Peer) Link {
	switch {
	case !p.Online:
		return Offline
	case p.CurAddr != "":
		return Direct
	}
	return Relayed
}
