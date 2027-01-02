// Package slot gives the subnet of a host's slot, WS_SLOT, which holds the host's guests'
// addresses. The Mac's side and the server's both read it.
package slot

import (
	"net/netip"
	"strconv"
)

// Last is the highest slot.
const Last = 15

// Range holds every slot's subnet. A LAN and the networks that a host advertises stay clear of it.
var Range = netip.MustParsePrefix("10.99.0.0/17")

// Of gives the slot of a number, and false where it lies outside 0 to Last.
func Of(n int) (Slot, bool) {
	if n < 0 || n > Last {
		return 0, false
	}
	return Slot(n), true
}

// Slot is a host's slot, 0 to Last.
type Slot uint8

// Parse reads a slot as WS_SLOT holds it: 0 to Last in decimal, with no sign, blank or leading zero.
func Parse(text string) (Slot, bool) {
	n, err := strconv.ParseUint(text, 10, 8)
	if err != nil || n > Last || strconv.FormatUint(n, 10) != text {
		return 0, false
	}
	return Slot(n), true
}

// Net is the slot's subnet, a /21: its third octets are 8 times the slot and the 7 above it. It has
// room for the guests and 1024 forks, as a stopped fork keeps its address.
func (s Slot) Net() netip.Prefix {
	a := Range.Addr().As4()
	a[2] += 8 * byte(s)
	return netip.PrefixFrom(netip.AddrFrom4(a), 21)
}
