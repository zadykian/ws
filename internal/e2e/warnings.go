package e2e

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// warning matches a line that warns (.github/workflows/README.md#the-warnings-check). A word counts
// alone, not in a name such as liberror-perl or a path. A line that starts as apt's W: and E: do
// warns too, after the guest's name that the host puts before each line of a guest's.
var warning = regexp.MustCompile(`(?i)(^|[^[:alnum:]_./-])(warn|warns|warning|warnings|hint|hints|` +
	`notice|notices|deprecated|deprecation|error|errors|cannot|unable|could not|ignoring)` +
	`([^[:alnum:]_-]|$)|^([[:alnum:]_.-]+: )?[[:space:]]*[WE]: `)

// escape matches a terminal's escape, as mise's colors.
var escape = regexp.MustCompile(`\x1b\[[0-9;?]*[A-Za-z]`)

// Warnings gives each line of out that warns, less its terminal escapes, in order. A carriage
// return ends a line too, as a redrawn line of progress holds one.
func Warnings(out string) []string {
	var found []string
	for line := range strings.SplitSeq(strings.ReplaceAll(out, "\r", "\n"), "\n") {
		if line = escape.ReplaceAllString(line, ""); warning.MatchString(line) {
			found = append(found, line)
		}
	}
	return found
}

// Clean returns nil where the command exited with code and printed no warning, on stdout or
// stderr. A warning fails a plan's exit 2, its answer, too. The error of a command that also
// exited otherwise names both.
func (r Result) Clean(code int) error {
	warned := Warnings(r.Stdout + "\n" + r.Stderr)
	if len(warned) == 0 {
		return r.Exits(code)
	}
	err := fmt.Errorf("the run printed %d warning lines, which no run may print:\n> %s",
		len(warned), strings.Join(warned, "\n> "))
	return errors.Join(r.Exits(code), err)
}
