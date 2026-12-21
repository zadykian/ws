package wire

import (
	"strings"
	"unicode"
)

// Printable replaces each control character of s with ?. A guest chose the text that crosses the
// wire, such as a label, a path or a note. The host's root reads it on a terminal, where an escape
// or a newline would forge a line.
func Printable(s string) string { return marked(s, "") }

// PrintableText is Printable for a text of several lines, such as a round's. It keeps the newline
// and the tab, and a line of CRLF ends by the newline alone.
func PrintableText(s string) string {
	return marked(strings.ReplaceAll(s, "\r\n", "\n"), "\n\t")
}

// marked replaces each control character of s with ?, but those of kept.
func marked(s, kept string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && !strings.ContainsRune(kept, r) {
			return '?'
		}
		return r
	}, s)
}
