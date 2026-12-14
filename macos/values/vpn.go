package values

import (
	"net/netip"
	"strings"
)

// vpnPairs checks that the VPN's two keys come together, and that the resolver is one that a
// tunnel can carry.
func vpnPairs(c Conf) []Error {
	held := 0
	for _, v := range []string{c.IkewardDNS, c.IkewardDomains} {
		// Blanks alone would give the profile's DNS no domain.
		if strings.TrimSpace(v) != "" {
			held++
		}
	}
	switch {
	case held == 0:
		return nil
	case held != 2:
		return []Error{{0, "WS_IKEWARD_DNS and WS_IKEWARD_DOMAINS go together"}}
	}
	// A loopback, link-local or multicast resolver lies on the Mac's side of the tunnel.
	if !netip.MustParseAddr(c.IkewardDNS).IsGlobalUnicast() {
		return []Error{{0, "WS_IKEWARD_DNS=" + c.IkewardDNS + " is no global unicast address: give the VPN's " +
			"resolver"}}
	}
	return nil
}
