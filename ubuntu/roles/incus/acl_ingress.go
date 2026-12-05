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
	ingressDescription = "ws: the tailnet and the host reach their guests"
	tailnetDescription = "the tailnet reaches its guest's address in the host's slot"
	hostSSHDescription = "the host reaches its guest's ssh"
)

// tailnet is Tailscale's range of device addresses, which the host forwards to a guest unchanged.
const tailnet = "100.64.0.0/10"

// IngressACL holds two allows for each guest, to its bridge and routed addresses. One lets the
// tailnet's range reach them. The other lets the host's bridge address reach TCP 22, for an ssh
// jump. Each NIC's default for ingress is drop, so the ACL holds allows alone.
func IngressACL(m effect.Machine, in values.Incus) object.Object {
	rules := []any{}
	for _, g := range in.Guests {
		routed := g.RoutedAddress()
		if routed == "" {
			continue
		}
		to := strings.Join([]string{g.Address, routed}, ",")
		rules = append(rules,
			map[string]any{
				"action": "allow", "state": "enabled", "source": tailnet, "destination": to,
				"description": g.Name + ": " + tailnetDescription,
			},
			map[string]any{
				"action": "allow", "state": "enabled", "source": hostAddress(in), "destination": to,
				"protocol": "tcp", "destination_port": "22", "description": g.Name + ": " + hostSSHDescription,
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
