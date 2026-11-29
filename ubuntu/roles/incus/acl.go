package incus

import (
	"context"
	"encoding/json"
	"fmt"
	"net/netip"
	"slices"
	"strings"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/ubuntu/roles/incus/object"
	"github.com/zadykian/ws/ubuntu/values"
)

// ACLName is the egress ACL that the bridge carries.
const ACLName = "ws-egress"

const (
	aclDescription   = "ws: a guest reaches the internet, and none of the private ranges"
	dropDescription  = "the private ranges, a provider's addresses and the host's own"
	allowDescription = "the rest, which is the internet"
)

// aclKind is incus network acl, whose edit takes these keys of an ACL (howto/network_acls).
var aclKind = object.Kind{
	Noun:   "network ACL",
	List:   []string{"network", "acl", "list"},
	Create: []string{"network", "acl", "create", object.NameArg},
	Edit:   []string{"network", "acl", "edit", object.NameArg},
	Keys:   []string{"description", "ingress", "egress", "config"},
}

// EgressACL drops what a guest sends to values.PrivateRanges, values.PlatformAddresses and the
// host's global addresses outside the ranges, and allows the rest. Its plan reads the host's
// addresses, so a VM's public address that moves edits the drop. Incus applies each drop before
// any allow, so the order of the rules means nothing. The bridge's default for egress is drop, so
// a guest reaches what an allow names alone. Ingress is ws-ingress's, not this one's.
func EgressACL(m effect.Machine) resource.Resource { return egressACL{m} }

type egressACL struct{ m effect.Machine }

// Plan reads the host's addresses, then plans the ACL that drops them.
func (a egressACL) Plan(ctx context.Context) ([]resource.Change, error) {
	own, err := publicAddresses(ctx, a.m)
	if err != nil {
		return nil, err
	}
	dropped := append(append(slices.Clone(values.PrivateRanges), values.PlatformAddresses...), own...)
	return object.Object{
		M: a.m, Kind: aclKind, Name: ACLName,
		Want: map[string]any{
			"description": aclDescription,
			"egress": []any{
				map[string]any{"action": "drop", "state": "enabled", "destination": strings.Join(dropped, ","), "description": dropDescription},
				map[string]any{"action": "allow", "state": "enabled", "description": allowDescription},
			},
		},
	}.Plan(ctx)
}

// ipLink is a link of `ip -j -4 address show`, with its addresses.
type ipLink struct {
	Addrs []struct {
		Local string `json:"local"`
	} `json:"addr_info"`
}

// publicAddresses are the host's global IPv4 addresses outside values.PrivateRanges, each as a
// /32, sorted and once each. A private one is dropped by its range already.
func publicAddresses(ctx context.Context, m effect.Machine) ([]string, error) {
	out, err := m.Run(ctx, "ip", "-j", "-4", "address", "show", "scope", "global")
	if err != nil {
		return nil, fmt.Errorf("ip -j -4 address show scope global: %w", err)
	}
	var links []ipLink
	if err := json.Unmarshal(out, &links); err != nil {
		return nil, fmt.Errorf("ip -j -4 address show scope global: its output is no JSON of the links: %w", err)
	}
	var addrs []netip.Addr
	for _, l := range links {
		for _, a := range l.Addrs {
			if a.Local == "" {
				continue // ip prints `{}` for an address that its scope filter drops
			}
			addr, err := netip.ParseAddr(a.Local)
			if err != nil || !addr.Is4() {
				return nil, fmt.Errorf("ip -j -4 address show scope global lists %q, which is no IPv4 address", a.Local)
			}
			if !values.IsPrivate(addr) {
				addrs = append(addrs, addr)
			}
		}
	}
	slices.SortFunc(addrs, netip.Addr.Compare)
	var own []string
	for _, a := range slices.Compact(addrs) {
		own = append(own, netip.PrefixFrom(a, 32).String())
	}
	return own, nil
}
