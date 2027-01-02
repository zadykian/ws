package values

import (
	"fmt"
	"net/netip"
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
	return Incus{Guests: []Guest{Guest{Name: MainName}.withDefaults(), Guest{Name: ReviewName}.withDefaults()}}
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
	return guestsCheck(i.Guests, i.Bridge())
}
