package check

import (
	"net/netip"
	"strings"
)

// Networks reports whether list is IPv4 networks split by blanks, each as CIDR takes one and none
// overlapping a network of reserved. Its characters are checked first, so that a list of any other
// kind fails alone.
func Networks(list string, reserved ...netip.Prefix) bool {
	if strings.Trim(list, "0123456789./ \t") != "" {
		return false
	}
	for _, field := range strings.Fields(list) {
		p, ok := CIDR(field)
		if !ok {
			return false
		}
		for _, c := range reserved {
			if p.Overlaps(c) {
				return false
			}
		}
	}
	return true
}
