// Package fault holds what a check of the host's doctor finds. A file hands each fault's subject to
// the host's bot (ubuntu/roles/notify/README.md).
package fault

import (
	"context"
	"errors"
	"io/fs"
	"path"
	"slices"
	"strings"
	"unicode"

	"github.com/zadykian/ws/engine/core/effect"
)

// Dir holds a file of subjects for each check that fails, under the check's own name. mise drops a
// check's output, so no report of the doctor's holds them.
const Dir = "/run/ws/doctor"

// Fault is one fault that a check finds. Its subject holds ws's own words and names alone, as the
// message passes a third party. It holds no count and no time, as each change of it sends one.
type Fault struct {
	// Subject is empty where the text says all.
	Subject string
	// Text is the line that the check prints.
	Text string
}

// Texts returns the faults' lines.
func Texts(faults []Fault) []string {
	var lines []string
	for _, f := range faults {
		lines = append(lines, f.Text)
	}
	return lines
}

// Write replaces the file of check by the faults' subjects, a line each.
func Write(m effect.Machine, check string, faults []Fault) error {
	var lines []string
	for _, f := range faults {
		if s := printable(f.Subject); s != "" && !slices.Contains(lines, s) {
			lines = append(lines, s)
		}
	}
	if err := makeDir(m); err != nil {
		return err
	}
	return m.WriteAtomic(path.Join(Dir, check), []byte(strings.Join(lines, "\n")+"\n"), effect.Attrs{Mode: 0o644})
}

// Read returns the subjects that check wrote, or none where it wrote no file, as one that timed out.
func Read(m effect.Machine, check string) ([]string, error) {
	text, err := m.ReadFile(path.Join(Dir, check))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return strings.FieldsFunc(string(text), func(r rune) bool { return r == '\n' }), err
}

// Clear empties Dir ahead of a doctor's run, so that a check that times out leaves no older subject.
func Clear(ctx context.Context, m effect.Machine) error {
	if _, err := m.RunRoot(ctx, "rm", "-rf", "--", Dir); err != nil {
		return err
	}
	return makeDir(m)
}

// printable keeps the printable ASCII of s, which holds each name of ws's. A word that ws does not
// choose, as a drive's name, could hold a newline, a letter's double or a mark that turns the text.
func printable(s string) string {
	return strings.Map(func(r rune) rune {
		if r > unicode.MaxASCII || !unicode.IsPrint(r) {
			return -1
		}
		return r
	}, s)
}

// makeDir makes Dir where none stands. The checks run side by side, so another may make it first.
func makeDir(m effect.Machine) error {
	for _, dir := range []string{path.Dir(Dir), Dir} {
		if _, err := m.Stat(dir); err == nil {
			continue
		} else if !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		if err := m.Mkdir(dir, 0o755); err != nil && !errors.Is(err, fs.ErrExist) {
			return err
		}
	}
	return nil
}
