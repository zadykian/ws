package incus

import (
	"net/netip"
	"strings"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/ubuntu/roles/incus/object"
	"github.com/zadykian/ws/ubuntu/values"
)

// IngressACLName is the ACL of what reaches the guests, on each NIC beside the egress ACL.
const IngressACLName = "ws-ingress"

const (
	ingressDescription = "ws: a tunnel's peer and the tailnet reach their guest"
	toGuestDescription = "a peer reaches its guest's own addresses"
	tailnetDescription = "the tailnet reaches its guest's address in the host's slot"
	hostSSHDescription = "the host reaches its guest's ssh"
)

// tailnet is Tailscale's range of device addresses, which the host forwards to a guest unchanged.
const tailnet = "100.64.0.0/10"

// IngressACL holds one allow for each peer of each guest's tunnel, to the guest's own addresses:
// its address on the bridge and the slot's. A peer of WS_IKEWARD_FORWARD_FROM takes the same: the
// host sends its packets to the VPN's floors before the guest sees them (tunnel's Forward). A guest
// in the host's slot has two allows more. One lets the tailnet's range reach its bridge and routed
// addresses. The other lets the host's bridge address reach its TCP 22, for an ssh jump. Each NIC's default
// for ingress is drop, so the ACL holds allows alone.
func IngressACL(m effect.Machine, in values.Incus, tunnels []values.GuestTunnel) object.Object {
	rules := []any{}
	for _, t := range tunnels {
		for _, p := range t.Peers {
			rules = append(rules, map[string]any{
				"action": "allow", "state": "enabled", "source": p.Address,
				"destination": strings.Join([]string{t.Guest.Address, t.SlotAddress().String()}, ","),
				"description": t.Guest.Name + ": " + toGuestDescription,
			})
		}
		routed := t.Guest.RoutedAddress()
		if routed == "" {
			continue
		}
		to := strings.Join([]string{t.Guest.Address, routed}, ",")
		rules = append(rules,
			map[string]any{
				"action": "allow", "state": "enabled", "source": tailnet, "destination": to,
				"description": t.Guest.Name + ": " + tailnetDescription,
			},
			map[string]any{
				"action": "allow", "state": "enabled", "source": hostAddress(in), "destination": to,
				"protocol": "tcp", "destination_port": "22", "description": t.Guest.Name + ": " + hostSSHDescription,
			})
	}
	return object.Object{
		M: m, Kind: aclKind, Name: IngressACLName,
		Want: map[string]any{"description": ingressDescription, "ingress": rules},
	}
}

// hostAddress is the bridge's own address, without its prefix length: what a host's connection to
// a guest comes from.
func hostAddress(in values.Incus) string {
	return netip.MustParsePrefix(in.BridgeAddress).Addr().String()
}
