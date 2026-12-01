package tunnel

import (
	"context"
	"fmt"
	"net/netip"
	"slices"
	"strconv"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/ubuntu/values"
)

// throws plans a throw of each floor in the table of each tunnel that lists a peer in
// WS_IKEWARD_FORWARD_FROM. A throw ends the table's lookup, so ikeward's rules route the packet:
// out ikeward0 while the VPN is up, and to no route while the VPN is down. A throw in a slot's table
// that no tunnel wants goes, as after the switch moved or the list emptied.
func (f Forward) throws(routes []ipRoute) []resource.Change {
	var changes []resource.Change
	for _, t := range f.Tunnels {
		if len(t.ForwardFrom) == 0 {
			continue
		}
		table := strconv.Itoa(t.Table())
		for _, floor := range f.Floors {
			if !slices.ContainsFunc(routes, func(r ipRoute) bool { return isThrow(r, table, floor) }) {
				changes = append(changes, addThrow{f.M, t, floor})
			}
		}
	}
	for _, r := range routes {
		table, err := strconv.Atoi(r.Table)
		if r.Type == "throw" && err == nil && table >= firstPriority && table <= lastPriority && !f.wantsThrow(r) {
			changes = append(changes, deleteThrow{f.M, r})
		}
	}
	return changes
}

// isThrow is whether r is the throw of floor in table. ip prints a host route as the address alone,
// with no /32, so the destination is parsed, not compared as text.
func isThrow(r ipRoute, table string, floor netip.Prefix) bool {
	return r.Type == "throw" && r.Table == table && dstPrefix(r.Dst) == floor
}

// dstPrefix reads the destination of a route as ip -j prints it: a prefix, an address, or default.
func dstPrefix(dst string) netip.Prefix {
	if dst == "default" {
		return netip.PrefixFrom(netip.IPv4Unspecified(), 0)
	}
	if p, err := netip.ParsePrefix(dst); err == nil {
		return p.Masked()
	}
	if a, err := netip.ParseAddr(dst); err == nil {
		return netip.PrefixFrom(a, a.BitLen())
	}
	return netip.Prefix{}
}

// wantsThrow is whether a tunnel that forwards wants the throw r.
func (f Forward) wantsThrow(r ipRoute) bool {
	return slices.ContainsFunc(f.Tunnels, func(t values.GuestTunnel) bool {
		return len(t.ForwardFrom) > 0 && slices.ContainsFunc(f.Floors, func(floor netip.Prefix) bool {
			return isThrow(r, strconv.Itoa(t.Table()), floor)
		})
	})
}

type addThrow struct {
	m     effect.Machine
	t     values.GuestTunnel
	floor netip.Prefix
}

func (c addThrow) String() string {
	return fmt.Sprintf("throw %s out of table %d, so that %s's forwarded peers reach the VPN", c.floor, c.t.Table(), c.t.Guest.Name)
}

func (c addThrow) Apply(ctx context.Context) error {
	_, err := c.m.RunRoot(ctx, "ip", "-4", "route", "replace", "throw", c.floor.String(), "table", strconv.Itoa(c.t.Table()))
	return err
}

type deleteThrow struct {
	m effect.Machine
	r ipRoute
}

func (c deleteThrow) String() string {
	return fmt.Sprintf("delete the throw of %s in table %s, which no guest's tunnel wants", c.r.Dst, c.r.Table)
}

func (c deleteThrow) Apply(ctx context.Context) error {
	_, err := c.m.RunRoot(ctx, "ip", "-4", "route", "delete", "throw", c.r.Dst, "table", c.r.Table)
	return err
}
