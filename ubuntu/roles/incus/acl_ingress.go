package incus

import (
	"strings"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/ubuntu/roles/incus/object"
	"github.com/zadykian/ws/ubuntu/values"
)

// IngressACLName is the ACL of what reaches the guests, on each NIC beside the egress ACL.
const IngressACLName = "ws-ingress"

const (
	ingressDescription = "ws: a tunnel's peer reaches its guest"
	toGuestDescription = "a peer reaches its guest's own addresses"
)

// IngressACL holds one allow for each peer of each guest's tunnel, to the guest's own addresses:
// its address on the bridge and the slot's. A peer of WS_IKEWARD_FORWARD_FROM takes the same: the
// host sends its packets to the VPN's floors before the guest sees them (tunnel's Forward). Each
// NIC's default for ingress is drop, so the ACL holds allows alone.
func IngressACL(m effect.Machine, tunnels []values.GuestTunnel) object.Object {
	rules := []any{}
	for _, t := range tunnels {
		for _, p := range t.Peers {
			rules = append(rules, map[string]any{
				"action": "allow", "state": "enabled", "source": p.Address,
				"destination": strings.Join([]string{t.Guest.Address, t.SlotAddress().String()}, ","),
				"description": t.Guest.Name + ": " + toGuestDescription,
			})
		}
	}
	return object.Object{
		M: m, Kind: aclKind, Name: IngressACLName,
		Want: map[string]any{"description": ingressDescription, "ingress": rules},
	}
}
