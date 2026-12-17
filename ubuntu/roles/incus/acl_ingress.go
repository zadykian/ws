package incus

import (
	"context"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/internal/tailnet"
	"github.com/zadykian/ws/ubuntu/roles/incus/object"
	"github.com/zadykian/ws/ubuntu/values"
)

// IngressACLName is the ACL of what reaches the guests, on each NIC beside the egress ACL.
const IngressACLName = "ws-ingress"

const (
	ingressDescription = "ws: the tailnet and the host reach their guests"
	tailnetDescription = "the tailnet reaches its guest"
	hostDescription    = "the host reaches every guest, for an ssh jump and Caddy's proxy"
)

// IngressACL lets the host's bridge address reach the bridge's subnet on every port. The rule names
// no guest, so it holds for a fork too. The tailnet's range reaches each listed guest, and no fork.
// Each NIC's default for ingress is drop, so the ACL holds allows alone. It refuses the
// addresses that Guests refuses, as the ACL would cut a moved guest off, and open a fork that holds
// a guest's address to the tailnet.
func IngressACL(ctx context.Context, m effect.Machine, in values.Incus) (object.Object, error) {
	held, err := Instances(ctx, m)
	if err != nil {
		return object.Object{}, err
	}
	if err := refuseAddresses(held, in.Guests); err != nil {
		return object.Object{}, err
	}
	rules := []any{map[string]any{
		"action": "allow", "state": "enabled", "source": in.BridgeIP().String(), "destination": in.BridgeSubnet(),
		"description": hostDescription,
	}}
	for _, g := range in.Guests {
		rules = append(rules, map[string]any{
			"action": "allow", "state": "enabled", "source": tailnet.Range.String(), "destination": g.Address,
			"description": g.Name + ": " + tailnetDescription,
		})
	}
	return object.Object{
		M: m, Kind: aclKind, Name: IngressACLName,
		Want: map[string]any{"description": ingressDescription, "ingress": rules},
	}, nil
}
