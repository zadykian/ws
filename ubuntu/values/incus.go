package values

import (
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"strings"

	"github.com/zadykian/ws/internal/cablenet"
	"github.com/zadykian/ws/internal/slot"
	"github.com/zadykian/ws/internal/tailnet"
)

// Incus is roles/incus's keys, which a host reads alone.
type Incus struct {
	// Slot is the host's slot: the host advertises its /24 to the tailnet, and each guest holds an
	// address in it. It defaults to 0, as on the Mac: a second host of one Mac sets another.
	Slot int `yaml:"WS_SLOT"`
	// PoolSource is the device that the ZFS pool takes whole: a partition, as
	// /dev/disk/by-partuuid/ID, or a whole disk, as /dev/disk/by-id/ID. Empty, the pool takes
	// ws-pool, the LVM volume that incus lvm makes in root's group.
	PoolSource string `yaml:"WS_INCUS_POOL_SOURCE"`
	// BridgeAddress is the bridge's address with its prefix length. Its subnet is the guests'.
	BridgeAddress string `yaml:"WS_INCUS_BRIDGE_ADDRESS"`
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

// BridgeSubnet is the bridge's subnet, as 10.100.0.0/24, which its address gives. A template reads
// it, so a file names the range that the values set.
func (i Incus) BridgeSubnet() string {
	return netip.MustParsePrefix(i.BridgeAddress).Masked().String()
}

// Sources are the addresses that the guests may send from, each with its port, in the guests'
// order.
func (i Incus) Sources() []Source {
	var sources []Source
	for _, g := range i.Guests {
		sources = append(sources, g.Sources()...)
	}
	return sources
}

// HostSlot is the host's slot. The parse refuses a WS_SLOT out of range, so a parsed host's holds.
func (i Incus) HostSlot() slot.Slot {
	s, _ := slot.Of(i.Slot)
	return s
}

// BridgeIP is the bridge's own address, without its prefix length: what the host sends to a guest
// from, and where Incus's dnsmasq answers the guests' names.
func (i Incus) BridgeIP() netip.Addr { return netip.MustParsePrefix(i.BridgeAddress).Addr() }

// SlotAddress is the host's own address in its slot, 10.99.H.B with B the last byte of the
// bridge's address, which no guest takes. The names service and Caddy bind it.
func (i Incus) SlotAddress() netip.Addr { return i.HostSlot().At(i.BridgeIP().As4()[3]) }

// OwnPoolText is "yes" where WS_INCUS_POOL_SOURCE is unset, so that the pool takes ws-pool beside
// root, and empty where it names a device. A spec's `set` reads it, as a `set` cannot be negated.
func (i Incus) OwnPoolText() string {
	if i.PoolSource != "" {
		return ""
	}
	return "yes"
}

// SlotRange is the range of the hosts' slots, which a guest may not claim as its source and no
// guest's subnet may overlap.
func (Incus) SlotRange() string { return slot.Range.String() }

func defaultIncus() Incus {
	return Incus{BridgeAddress: "10.100.0.1/24", BridgeDNS: []string{"9.9.9.9", "1.1.1.1"},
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
	if problems := AddressProblems(i.BridgeAddress); len(problems) > 0 {
		return errors.New("WS_INCUS_BRIDGE_ADDRESS: " + strings.Join(problems, " "))
	}
	parsed, err := netip.ParsePrefix(i.BridgeAddress)
	if err != nil {
		return fmt.Errorf("WS_INCUS_BRIDGE_ADDRESS %q is not an address with its prefix length, as 10.100.0.1/24: %w", i.BridgeAddress, err)
	}
	if last := parsed.Addr().As4()[3]; last == 0 || last == 255 {
		return fmt.Errorf("WS_INCUS_BRIDGE_ADDRESS %s ends in .%d: its last byte is the host's in its slot, and a slot's .0 and .255 are no host's", i.BridgeAddress, last)
	}
	bridge := parsed.Masked()
	if !inPrivateRanges(bridge) {
		return fmt.Errorf("WS_INCUS_BRIDGE_ADDRESS %s is outside the private ranges", i.BridgeAddress)
	}
	if bridge.Overlaps(slot.Range) {
		return fmt.Errorf("WS_INCUS_BRIDGE_ADDRESS %s overlaps %s, the hosts' slots", i.BridgeAddress, slot.Range)
	}
	if bridge.Overlaps(cablenet.Net) {
		return fmt.Errorf("WS_INCUS_BRIDGE_ADDRESS %s overlaps %s, the cable's subnet", i.BridgeAddress, cablenet.Net)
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
	return guestsCheck(i.Guests, parsed, i.SlotAddress())
}
