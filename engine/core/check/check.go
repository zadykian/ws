// Package check holds the pure checks of the forms that ws takes: a name, a port, a public key
// and a release.
package check

import (
	"strconv"
	"strings"
)

// Name reports whether s is DNS labels joined by dots, of 63 characters at most each, and 253 in
// all.
func Name(s string) bool {
	if s == "" || len(s) > 253 {
		return false
	}
	for _, label := range strings.Split(s, ".") {
		if label == "" || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, c := range label {
			if c != '-' && (c < '0' || c > '9') && (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') {
				return false
			}
		}
	}
	return true
}

// Port reports whether s is 1 to 65535, with no leading zero or sign.
func Port(s string) bool {
	n, err := strconv.Atoi(s)
	return err == nil && n >= 1 && n <= 65535 && s == strconv.Itoa(n)
}
