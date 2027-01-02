package values

import (
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"strings"

	"github.com/zadykian/ws/internal/slot"
	"github.com/zadykian/ws/internal/tailnet"
)

// Incus is roles/incus's keys, which a host reads alone.
type Incus struct {
	// Slot is the host's slot H, whose /21 is the guests' subnet: the bridge is at 10.99.(8H).1, and the
	// host advertises the subnet to the tailnet. It defaults to 0, as on the Mac: a second host of one
	// Mac sets another.
	Slot int `yaml:"WS_SLOT"`
	// PoolSource is the device that the ZFS pool takes whole: a partition, as
	// /dev/disk/by-partuuid/ID, or a whole disk, as /dev/disk/by-id/ID. Empty, the pool takes
	// ws-pool, the LVM volume that incus lvm makes in root's group.
	PoolSource string `yaml:"WS_INCUS_POOL_SOURCE"`
	// BridgeDNS are the resolvers that the bridge's DHCP hands to the guests.
	BridgeDNS []string `yaml:"WS_INCUS_BRIDGE_DNS"`
	// Guests are the guests that the host runs, each with its address and limits: main and review
	// where the file sets none. A list replaces both, and an empty one runs none.
	Guests []Guest `yaml:"WS_INCUS_GUESTS"`
}

// PrivateRanges are the IPv4 destinations that a guest never reaches. The egress ACL drops them,
// and the host's global addresses outside them, as a cloud VM's public one, so that no guest
// reaches the host's services.
var PrivateRanges = []string{
	"10.0.0.0/8", tailnet.Range.String(), "169.254.0.0/16", "172.16.0.0/12", "192.168.0.0/16", "224.0.0.0/4",
	"255.255.255.255/32",
}

// PlatformAddresses are a provider's own addresses outside PrivateRanges, which the egress ACL
// drops too: Azure's, which serves its agent and DNS. waagent lets root's packets alone reach it,
// but a guest's forwarded packet never meets that rule.
var PlatformAddresses = []string{"168.63.129.16/32"}

// inPrivateRanges reports whether the whole of subnet lies in one of PrivateRanges.
func inPrivateRanges(subnet netip.Prefix) bool {
	return slices.ContainsFunc(PrivateRanges, func(r string) bool {
		p := netip.MustParsePrefix(r)
		return p.Bits() <= subnet.Bits() && p.Contains(subnet.Addr())
	})
}

// IsPrivate reports whether addr lies in one of PrivateRanges.
func IsPrivate(addr netip.Addr) bool { return inPrivateRanges(netip.PrefixFrom(addr, 32)) }

// GuestNames are the names of the guests that the host runs, in the list's order.
func (i Incus) GuestNames() []string {
	names := make([]string, 0, len(i.Guests))
	for _, g := range i.Guests {
		names = append(names, g.Name)
	}
	return names
}

// BridgeSubnet is the guests' subnet, as text for a template: the whole of the host's slot, as
// 10.99.16.0/21 for slot 2.
func (i Incus) BridgeSubnet() string { return i.HostSlot().Net().String() }

// Bridge is the bridge's address in the host's slot, with the subnet's length, as 10.99.16.1/21.
func (i Incus) Bridge() netip.Prefix {
	return netip.PrefixFrom(i.BridgeIP(), i.HostSlot().Net().Bits())
}

// HostSlot is the host's slot. The parse refuses a WS_SLOT out of range, so a parsed host's holds.
func (i Incus) HostSlot() slot.Slot {
	s, _ := slot.Of(i.Slot)
	return s
}

// BridgeIP is the bridge's own address, without its prefix length: what the host sends to a guest
// from, and where Incus's dnsmasq answers the guests' names.
func (i Incus) BridgeIP() netip.Addr { return i.HostSlot().Net().Addr().Next() }

// OwnPoolText is "yes" where WS_INCUS_POOL_SOURCE is unset, so that the pool takes ws-pool beside
// root, and empty where it names a device. A spec's `set` reads it, as a `set` cannot be negated.
func (i Incus) OwnPoolText() string {
	if i.PoolSource != "" {
		return ""
	}
	return "yes"
}

func defaultIncus() Incus {
	return Incus{BridgeDNS: []string{"9.9.9.9", "1.1.1.1"},
		Guests: []Guest{Guest{Name: MainName}.withDefaults(), Guest{Name: ReviewName}.withDefaults()}}
}

// check refuses the values that the role's objects could not hold. An unset device passes: the
// pool takes ws-pool beside root.
func (i Incus) check() error {
	if _, ok := slot.Of(i.Slot); !ok {
		return fmt.Errorf("WS_SLOT is %d: it takes a slot from 0 to %d", i.Slot, slot.Last)
	}
	if i.PoolSource != "" && (!strings.HasPrefix(i.PoolSource, "/dev/") ||
		strings.ContainsFunc(i.PoolSource, func(r rune) bool { return r <= ' ' || r == 0x7f })) {
		return fmt.Errorf("WS_INCUS_POOL_SOURCE %q is not a device's path, as /dev/disk/by-partuuid/ID or /dev/disk/by-id/ID", i.PoolSource)
	}
	if len(i.BridgeDNS) == 0 {
		return errors.New("WS_INCUS_BRIDGE_DNS is empty: name a resolver, as 9.9.9.9")
	}
	seen := map[netip.Addr]bool{}
	for _, s := range i.BridgeDNS {
		ip, err := netip.ParseAddr(s)
		if err != nil || !ip.Is4() || !ip.IsGlobalUnicast() {
			return fmt.Errorf("WS_INCUS_BRIDGE_DNS holds %q: each takes one IPv4 address, as 9.9.9.9", s)
		}
		if seen[ip] {
			return fmt.Errorf("WS_INCUS_BRIDGE_DNS holds %s twice", s)
		}
		seen[ip] = true
		if IsPrivate(ip) {
			return fmt.Errorf("WS_INCUS_BRIDGE_DNS holds the private address %s, which the guests' egress ACL drops: name a public resolver", s)
		}
		if slices.Contains(PlatformAddresses, netip.PrefixFrom(ip, 32).String()) {
			return fmt.Errorf("WS_INCUS_BRIDGE_DNS holds the provider's address %s, which the guests' egress ACL drops: name another resolver", s)
		}
	}
	return guestsCheck(i.Guests, i.Bridge())
}
