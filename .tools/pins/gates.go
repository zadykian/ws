package main

import (
	"context"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
)

// gatePinsFile is the gates' data file, which .tools/run reads.
const gatePinsFile = ".tools/gate-pins.txt"

// gatePin is a gate's pin: the lines of one NAME, one a platform. Each holds the fields NAME
// VERSION TAG PLATFORM URL MEMBER SHA256.
type gatePin struct {
	name, version, tag string
	// lines are the pin's lines, as their index in the file and their fields.
	lines []gateLine
}

type gateLine struct {
	index  int
	fields []string
}

// parseGates reads the data file's text into its lines and its pins, in the file's order.
func parseGates(text string) ([]string, []*gatePin, error) {
	lines := strings.Split(text, "\n")
	var pins []*gatePin
	byName := map[string]*gatePin{}
	for i, line := range lines {
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) != 7 || strings.Join(fields, " ") != line {
			return nil, nil, fmt.Errorf("%s:%d holds no 7 fields parted by one space each", gatePinsFile, i+1)
		}
		p, ok := byName[fields[0]]
		if !ok {
			p = &gatePin{name: fields[0], version: fields[1], tag: fields[2]}
			byName[p.name] = p
			pins = append(pins, p)
		}
		if fields[1] != p.version || fields[2] != p.tag {
			return nil, nil, fmt.Errorf("%s:%d differs from %s's first line in its version or tag", gatePinsFile, i+1, p.name)
		}
		p.lines = append(p.lines, gateLine{index: i, fields: fields})
	}
	return lines, pins, nil
}

// releaseRepo returns the owner/repo of a URL of a GitHub release's file that names its tag by
// {tag}, as https://github.com/O/R/releases/download/{tag}/FILE.
func releaseRepo(url string) (string, bool) {
	rest, ok := strings.CutPrefix(url, "https://github.com/")
	if !ok {
		return "", false
	}
	repo, file, ok := strings.Cut(rest, "/releases/download/{tag}/")
	if !ok || strings.Count(repo, "/") != 1 || strings.Contains(file, "/") {
		return "", false
	}
	return repo, true
}

// versionOf returns the version that tag names in the form form, as v{version}.
func versionOf(tag, form string) (string, error) {
	prefix, ok := strings.CutSuffix(form, "{version}")
	if !ok || strings.Contains(prefix, "{") {
		return "", fmt.Errorf("the tag form %s does not end in {version}", form)
	}
	version, ok := strings.CutPrefix(tag, prefix)
	if !ok || version == "" {
		return "", fmt.Errorf("the tag %s does not fit the form %s", tag, form)
	}
	return version, nil
}

// newer reports whether version comes after pin, field by field, numerically where both fields
// are numbers. A field more makes a version newer, as 1.0.1 is newer than 1.0.
func newer(version, pin string) bool {
	split := func(r rune) bool { return r == '.' || r == '-' || r == '+' }
	a, b := strings.FieldsFunc(version, split), strings.FieldsFunc(pin, split)
	for i := range min(len(a), len(b)) {
		x, errX := strconv.ParseUint(a[i], 10, 64)
		y, errY := strconv.ParseUint(b[i], 10, 64)
		switch {
		case errX == nil && errY == nil && x != y:
			return x > y
		case (errX != nil || errY != nil) && a[i] != b[i]:
			return a[i] > b[i]
		}
	}
	return len(a) > len(b)
}

// gates bumps each gate whose file is a GitHub release's to the latest release, with each
// platform's sum. A gate held, or fetched from elsewhere, stays.
func (t *tree) gates(ctx context.Context) error {
	file := filepath.Join(t.root, gatePinsFile)
	text, err := os.ReadFile(file) //nolint:gosec // the tree's own data file
	if err != nil {
		return err
	}
	lines, pins, err := parseGates(string(text))
	if err != nil {
		return err
	}
	moved := false
	for _, p := range pins {
		if _, held := holds[p.name]; held {
			continue
		}
		repo, ok := releaseRepo(p.lines[0].fields[4])
		if !ok {
			t.r.unchecked = append(t.r.unchecked, pinAt{id: p.name, where: fmt.Sprintf("%s:%d", gatePinsFile, p.lines[0].index+1)})
			continue
		}
		rel, err := t.gh.latest(ctx, repo)
		if err != nil {
			return err
		}
		version, err := versionOf(rel.Tag, p.tag)
		if err != nil {
			return fmt.Errorf("gate %s: %w", p.name, err)
		}
		if !t.r.ahead(p.name, p.version, version) {
			continue
		}
		fill := strings.NewReplacer("{tag}", rel.Tag, "{version}", version)
		for _, l := range p.lines {
			sum, err := t.gh.sum(ctx, repo, rel, path.Base(fill.Replace(l.fields[4])))
			if err != nil {
				return fmt.Errorf("gate %s: %w", p.name, err)
			}
			l.fields[1], l.fields[6] = version, sum
			lines[l.index] = strings.Join(l.fields, " ")
		}
		t.r.moves = append(t.r.moves, move{id: p.name, old: p.version, new: version})
		moved = true
	}
	if !moved {
		return nil
	}
	return os.WriteFile(file, []byte(strings.Join(lines, "\n")), 0o644) //nolint:gosec // a file of the tree, which git keeps at 0644
}
