// Package slot gives the tunnel of a server's slot, WS_SLOT. Slot N's subnet is 10.99.N.0/24, with
// the server at .1 and the Mac at .2. A host's slot holds its guests' addresses too, each at its
// own last byte. The Mac's side and the server's both read it.
package slot

import (
	"net/netip"
	"strconv"
)

// Last is the highest slot.
const Last = 15

// Range holds every slot's subnet. A LAN and a tunnel's routed networks stay clear of it.
var Range = netip.MustParsePrefix("10.99.0.0/20")

// Of gives the slot of a number, and false where it lies outside 0 to Last.
func Of(n int) (Slot, bool) {
	if n < 0 || n > Last {
		return 0, false
	}
	return Slot(n), true
}

// Slot is a server's slot, 0 to Last. The zero value is slot 0, whose ends ws had before slots.
type Slot uint8

// Parse reads a slot as WS_SLOT holds it: 0 to Last in decimal, with no sign, blank or leading zero.
func Parse(text string) (Slot, bool) {
	n, err := strconv.ParseUint(text, 10, 8)
	if err != nil || n > Last || strconv.FormatUint(n, 10) != text {
		return 0, false
	}
	return Slot(n), true
}

// Net is the slot's subnet.
func (s Slot) Net() netip.Prefix {
	a := Range.Addr().As4()
	a[2] += byte(s)
	return netip.PrefixFrom(netip.AddrFrom4(a), 24)
}

// Server is the server's end of the tunnel, the subnet's .1.
func (s Slot) Server() netip.Addr {
	return s.Net().Addr().Next()
}

// Mac is the Mac's end of the tunnel, the subnet's .2.
func (s Slot) Mac() netip.Addr {
	return s.Server().Next()
}

// At is the address of the slot's subnet that ends in last, as a guest's in its host's slot.
func (s Slot) At(last byte) netip.Addr {
	a := s.Net().Addr().As4()
	a[3] = last
	return netip.AddrFrom4(a)
}

// Wg0 is wg0's address on the server, with its subnet's length: 10.99.N.1/24.
func (s Slot) Wg0() netip.Prefix {
	return netip.PrefixFrom(s.Server(), s.Net().Bits())
}

// Find gives the slot whose server end is a, as wg0's address names it.
func Find(a netip.Addr) (Slot, bool) {
	for s := Slot(0); s <= Last; s++ {
		if s.Server() == a {
			return s, true
		}
	}
	return 0, false
}
