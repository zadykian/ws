package incus

import (
	"context"
	"encoding/binary"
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

// ACLName is the egress ACL that each guest's and fork's NIC carries.
const ACLName = "ws-egress"

const (
	aclDescription    = "ws: a guest reaches the internet, and none of the private ranges"
	vpnACLDescription = "ws: a guest reaches the internet and the VPN's floors, and no other private range"
	dropDescription   = "the private ranges, a provider's addresses and the host's own"
	allowDescription  = "the rest, which is the internet"
)

// allIPv4 is the allow's destination. An allow with none would accept a frame of any ether type,
// whose source no filter reads.
const allIPv4 = "0.0.0.0/0"

// aclKind is incus network acl (howto/network_acls).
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
// any allow, so the order of the rules means nothing. A NIC's default for egress is drop, so a
// guest reaches what an allow names alone. Ingress is ws-ingress's, not this one's. The drop takes
// the private ranges less the VPN's floors, which are none with the VPN off. An allow of a floor
// would never match after a drop of its range. The host's addresses in a floor stay dropped,
// ikeward0's aside.
func EgressACL(m effect.Machine, floors []netip.Prefix) resource.Resource {
	description := aclDescription
	if len(floors) > 0 {
		description = vpnACLDescription
	}
	return egressACL{m: m, description: description, floors: floors}
}

type egressACL struct {
	m           effect.Machine
	description string
	floors      []netip.Prefix
}

// Plan reads the host's addresses, then plans the ACL that drops them.
func (a egressACL) Plan(ctx context.Context) ([]resource.Change, error) {
	var ranges []netip.Prefix
	for _, r := range values.PrivateRanges {
		ranges = append(ranges, without(netip.MustParsePrefix(r), a.floors)...)
	}
	own, err := ownAddresses(ctx, a.m, ranges)
	if err != nil {
		return nil, err
	}
	var dropped []string
	for _, r := range ranges {
		dropped = append(dropped, r.String())
	}
	dropped = append(append(dropped, values.PlatformAddresses...), own...)
	return object.Object{
		M: a.m, Kind: aclKind, Name: ACLName,
		Want: map[string]any{
			"description": a.description,
			"egress": []any{
				map[string]any{"action": "drop", "state": "enabled", "destination": strings.Join(dropped, ","), "description": dropDescription},
				map[string]any{"action": "allow", "state": "enabled", "destination": allIPv4, "description": allowDescription},
			},
		},
	}.Plan(ctx)
}

// without returns the prefixes that cover r less every floor, fewest first. That is r whole where
// no floor overlaps it, nothing where one holds it, and else its two halves, each in turn.
func without(r netip.Prefix, floors []netip.Prefix) []netip.Prefix {
	overlaps := false
	for _, f := range floors {
		if f.Bits() <= r.Bits() && f.Contains(r.Addr()) {
			return nil
		}
		overlaps = overlaps || f.Overlaps(r)
	}
	if !overlaps {
		return []netip.Prefix{r}
	}
	low := netip.PrefixFrom(r.Addr(), r.Bits()+1)
	high := netip.PrefixFrom(lastOf(low).Next(), r.Bits()+1)
	return append(without(low, floors), without(high, floors)...)
}

// lastOf is the last address of an IPv4 prefix.
func lastOf(p netip.Prefix) netip.Addr {
	a := p.Addr().As4()
	n := binary.BigEndian.Uint32(a[:]) | (uint32(1)<<(32-p.Bits()) - 1)
	binary.BigEndian.PutUint32(a[:], n)
	return netip.AddrFrom4(a)
}

// tunnelLink is the VPN's link, which ikeward makes as the tunnel comes up.
const tunnelLink = "ikeward0"

// ipLink is a link of `ip -j -4 address show`, with its addresses.
type ipLink struct {
	Name  string `json:"ifname"`
	Addrs []struct {
		Local string `json:"local"`
	} `json:"addr_info"`
}

// ownAddresses are the host's global IPv4 addresses outside dropped, each as a /32, sorted and
// once each. One inside a dropped range is dropped by its range already. ikeward0's are left out,
// as they come and go with the tunnel: ufw's input rules keep a guest from the host there.
func ownAddresses(ctx context.Context, m effect.Machine, dropped []netip.Prefix) ([]string, error) {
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
		if l.Name == tunnelLink {
			continue
		}
		for _, a := range l.Addrs {
			if a.Local == "" {
				continue // ip prints `{}` for an address that its scope filter drops
			}
			addr, err := netip.ParseAddr(a.Local)
			if err != nil || !addr.Is4() {
				return nil, fmt.Errorf("ip -j -4 address show scope global lists %q, which is no IPv4 address", a.Local)
			}
			if !slices.ContainsFunc(dropped, func(p netip.Prefix) bool { return p.Contains(addr) }) {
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
