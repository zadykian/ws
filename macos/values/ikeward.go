package values

import (
	"fmt"
	"net/netip"
	"slices"
	"strings"
)

// ikewardPairs checks that the three ikeward keys come together, that ikeward takes each floor, and
// that the resolver lies in a floor. It checks that a domain that WS_RESOLVERS names too names the resolver there.
func ikewardPairs(c Conf) []Error {
	held := 0
	for _, v := range []string{c.IkewardDNS, c.IkewardDomains, c.IkewardFloors} {
		// Blanks alone give install no --domain or --floor, which ikeward's flags refuse.
		if strings.TrimSpace(v) != "" {
			held++
		}
	}
	switch {
	case held == 0:
		return nil
	case held != 3:
		return []Error{{0, "WS_IKEWARD_DNS, WS_IKEWARD_DOMAINS and WS_IKEWARD_FLOORS go together"}}
	}
	var floors []netip.Prefix
	for _, f := range strings.Fields(c.IkewardFloors) {
		p := netip.MustParsePrefix(f)
		why := floorRefusal(p)
		// ikeward's settings check refuses a floor that comes twice, after the Nano's touches.
		if why == "" && slices.Contains(floors, p) {
			why = "given twice, which ikeward refuses: give each floor once"
		}
		if why != "" {
			return []Error{{0, "WS_IKEWARD_FLOORS's " + f + " is " + why}}
		}
		floors = append(floors, p)
	}
	// ikeward's settings check takes a global unicast resolver alone, after the Nano's touches.
	if !netip.MustParseAddr(c.IkewardDNS).IsGlobalUnicast() {
		return []Error{{0, "WS_IKEWARD_DNS=" + c.IkewardDNS + " is no global unicast address, which ikeward " +
			"refuses: give the VPN's resolver, not a loopback, link-local, multicast or broadcast one, nor 0.0.0.0"}}
	}
	if !inFloor(c.IkewardDNS, c.IkewardFloors) {
		return []Error{{0, "WS_IKEWARD_DNS=" + c.IkewardDNS + " is in no floor of WS_IKEWARD_FLOORS: " +
			"ikeward routes a resolver inside a floor alone"}}
	}
	if apart := unanswered(c.IkewardDomains, c.IkewardDNS, c.Resolvers); len(apart) > 0 {
		return []Error{{0, fmt.Sprintf("WS_IKEWARD_DOMAINS's %s is a WS_RESOLVERS domain too, which lacks "+
			"WS_IKEWARD_DNS=%s: /etc/resolver holds one file a domain", apart[0], c.IkewardDNS)}}
	}
	return nil
}

// ikewardMinBits is the shortest prefix of a floor that ikeward's install takes, its routing.MinBits.
const ikewardMinBits = 8

// floorRefusal says why ikeward's install on macOS refuses floor, or nothing where it takes it. It
// mirrors the two refusals that need no VPN server's address, so that they come before the Nano's
// touches.
func floorRefusal(floor netip.Prefix) string {
	switch {
	case floor.Bits() < ikewardMinBits:
		return fmt.Sprintf("wider than /%d, which ikeward refuses: it would take the VPN server's own traffic",
			ikewardMinBits)
	case floor.Bits() == 32:
		wider := netip.PrefixFrom(floor.Addr(), 31).Masked()
		return "a /32, which ikeward refuses on macOS: a grant's route would replace it: give its /31, " +
			wider.String()
	}
	return ""
}

// inFloor reports whether the address dns lies in one of the networks of floors. Both passed their
// own checks.
func inFloor(dns, floors string) bool {
	a := netip.MustParseAddr(dns)
	return slices.ContainsFunc(strings.Fields(floors), func(f string) bool {
		return netip.MustParsePrefix(f).Contains(a)
	})
}

// unanswered returns the domains that the resolvers list names without the address dns, in order.
func unanswered(domains, dns, resolvers string) []string {
	answers := map[string][]string{}
	for _, pair := range strings.Fields(resolvers) {
		domain, addresses, _ := strings.Cut(pair, "=")
		answers[domain] = strings.Split(addresses, ",")
	}
	var apart []string
	for _, d := range strings.Fields(domains) {
		if addresses, named := answers[d]; named && !slices.Contains(addresses, dns) {
			apart = append(apart, d)
		}
	}
	return apart
}
