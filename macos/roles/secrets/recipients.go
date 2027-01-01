package secrets

import (
	"cmp"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
)

// The header of the table of recipients, and the forms of a line that WithRecipients writes there. A
// label is a TOML bare key.
var (
	recipientTable = regexp.MustCompile(`^\s*\[\s*providers\s*\.\s*` + SharedProvider + `\s*\.\s*recipients\s*\]\s*(#.*)?$`)
	recipientLabel = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)
	recipientLine  = regexp.MustCompile(`^\s*[A-Za-z0-9_-]+\s*=\s*"[^"\\]*"\s*$`)
)

// WithRecipients is SharedFile's text with its table of recipients holding r alone, as labelOrder
// orders it. It keeps every other byte, as a TOML encoder would drop fnox's comments and reorder its
// tables. A table that holds a line of another form stops it, as a rewrite would lose that line.
func WithRecipients(text []byte, r map[string]string) ([]byte, error) {
	for label, recipient := range r {
		if !recipientLabel.MatchString(label) {
			return nil, fmt.Errorf("the label %q is no TOML bare key of letters, digits, _ and -", label)
		}
		if !ageRecipient.MatchString(recipient) {
			return nil, fmt.Errorf("the recipient of %s is no age recipient, age1 and lowercase bech32", label)
		}
	}
	lines := strings.SplitAfter(string(text), "\n")
	start := slices.IndexFunc(lines, func(l string) bool { return recipientTable.MatchString(strings.TrimRight(l, "\n")) })
	if start < 0 {
		return nil, fmt.Errorf("no table [providers.%s.recipients] of its own lines", SharedProvider)
	}
	end := len(lines)
	for i := start + 1; i < len(lines); i++ {
		if strings.HasPrefix(strings.TrimSpace(lines[i]), "[") {
			end = i
			break
		}
	}
	// The table's blank lines before its first entry and after its last stay where they are.
	body := lines[start+1 : end]
	first, last := len(body), -1
	for i, l := range body {
		switch {
		case strings.TrimSpace(l) == "":
		case recipientLine.MatchString(strings.TrimRight(l, "\n")):
			first, last = min(first, i), i
		default:
			return nil, fmt.Errorf("the table [providers.%s.recipients] holds a line other than "+
				"label = \"recipient\", which ws would lose as it rewrites the table: %q", SharedProvider, strings.TrimSpace(l))
		}
	}
	var b strings.Builder
	b.WriteString(strings.Join(lines[:start+1], ""))
	if !strings.HasSuffix(lines[start], "\n") {
		b.WriteString("\n")
	}
	if last < 0 {
		// A table of no entry keeps its blank lines after the new ones.
		first = 0
	}
	b.WriteString(strings.Join(body[:first], ""))
	for _, label := range labelOrder(r) {
		fmt.Fprintf(&b, "%s = \"%s\"\n", label, r[label])
	}
	b.WriteString(strings.Join(body[last+1:], ""))
	b.WriteString(strings.Join(lines[end:], ""))

	out := []byte(b.String())
	back, err := parseConfig(out)
	if err != nil {
		return nil, fmt.Errorf("the rewritten table [providers.%s.recipients] reads back as no fnox file: %w", SharedProvider, err)
	}
	if !maps.Equal(back.Recipients, r) {
		return nil, fmt.Errorf("the rewritten table [providers.%s.recipients] reads back as other recipients: "+
			"the file sets them elsewhere too", SharedProvider)
	}
	return out, nil
}

// labelOrder is the order of a table's labels: the Nano's, the backup's, the fleet's, then any
// other by name.
func labelOrder(r map[string]string) []string {
	rank := func(label string) int {
		switch label {
		case NanoLabel:
			return 0
		case BackupLabel:
			return 1
		case FleetLabel:
			return 2
		}
		return 3
	}
	return slices.SortedFunc(maps.Keys(r), func(a, b string) int {
		return cmp.Or(cmp.Compare(rank(a), rank(b)), cmp.Compare(a, b))
	})
}
