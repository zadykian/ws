// Package tailnet holds what both sides know of the tailnet: the tag that a host's node wears and
// the range of its addresses. It reads the client's status and prefs under one rule.
package tailnet

import "net/netip"

// HostTag is the tag that a host's node joins under. The policy's tagOwners names it, and the Mac
// finds its hosts by it.
const HostTag = "tag:ws-host"

// Range is Tailscale's range of device addresses, which a host forwards to a guest unchanged.
var Range = netip.MustParsePrefix("100.64.0.0/10")
