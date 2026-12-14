package incus

import (
	"strings"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/internal/tailnet"
	"github.com/zadykian/ws/ubuntu/roles/incus/object"
	"github.com/zadykian/ws/ubuntu/values"
)

// IngressACLName is the ACL of what reaches the guests, on each NIC beside the egress ACL.
const IngressACLName = "ws-ingress"

const (
	ingressDescription = "ws: the tailnet and the host reach their guests"
	tailnetDescription = "the tailnet reaches its guest's address in the host's slot"
	hostSSHDescription = "the host reaches its guest's ssh"
	slotDescription    = "the host's slot address reaches every guest's ports, as Caddy proxies to them"
)

// IngressACL holds two allows for each guest, to its bridge and routed addresses. One lets the
// tailnet's range reach them. The other lets the host's bridge address reach TCP 22, for an ssh
// jump. One more lets the slot address reach the bridge's subnet on every port, so it names no
// guest and holds for a fork. Each NIC's default for ingress is drop, so the ACL holds allows alone.
func IngressACL(m effect.Machine, in values.Incus) object.Object {
	rules := []any{map[string]any{
		"action": "allow", "state": "enabled", "source": in.SlotAddress().String(), "destination": in.BridgeSubnet(),
		"description": slotDescription,
	}}
	for _, g := range in.Guests {
		to := strings.Join([]string{g.Address, g.RoutedAddress()}, ",")
		rules = append(rules,
			map[string]any{
				"action": "allow", "state": "enabled", "source": tailnet.Range.String(), "destination": to,
				"description": g.Name + ": " + tailnetDescription,
			},
			map[string]any{
				"action": "allow", "state": "enabled", "source": in.BridgeIP().String(), "destination": to,
				"protocol": "tcp", "destination_port": "22", "description": g.Name + ": " + hostSSHDescription,
			})
	}
	return object.Object{
		M: m, Kind: aclKind, Name: IngressACLName,
		Want: map[string]any{"description": ingressDescription, "ingress": rules},
	}
}
