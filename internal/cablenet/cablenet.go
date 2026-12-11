// Package cablenet fixes the cable's subnet once, for both sides. No key sets it, so the Mac dials
// the address that the server holds.
package cablenet

import (
	"encoding/binary"
	"net/netip"
)

// Net is the cable's subnet.
var Net = netip.MustParsePrefix("10.77.0.0/30")

// Server is the server's end of the cable.
func Server() netip.Addr {
	return Net.Addr().Next()
}

// ServerPrefix is the server's address on the cable, with the subnet's length.
func ServerPrefix() netip.Prefix {
	return netip.PrefixFrom(Server(), Net.Bits())
}

// Mac is the Mac's end of the cable.
func Mac() netip.Addr {
	return Server().Next()
}

// Mask is the subnet's mask in dotted form, as networksetup takes it.
func Mask() string {
	var m [4]byte
	binary.BigEndian.PutUint32(m[:], ^uint32(0)<<(32-Net.Bits()))
	return netip.AddrFrom4(m).String()
}
