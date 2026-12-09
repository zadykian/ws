package wire

import (
	"strings"
	"unicode"
)

// Printable replaces each control character of s with ?. A guest chose the text that crosses the
// wire, such as a label, a path or a note, and the host's root reads it on a terminal, where an
// escape or a newline would forge a line.
func Printable(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return '?'
		}
		return r
	}, s)
}
