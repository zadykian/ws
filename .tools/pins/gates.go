package main

import (
	"context"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

// gatePinsFile is the gates' data file, which .tools/run reads.
const gatePinsFile = ".tools/gate-pins.txt"

// gatePin is a gate's pin: the lines of one NAME, one a platform. Each holds the fields NAME
// VERSION TAG PLATFORM URL MEMBER SHA256. A VERSION of the form FILE#KEY follows the pin of mise's
// tool KEY in the [tools] of FILE, a path from the tree's root.
type gatePin struct {
	name, version, tag string
	// lines are the pin's lines, as their index in the file and their fields.
	lines []gateLine
}

// follows returns the file and mise's tool whose pin gives the gate its version, and whether it
// follows one.
func (p *gatePin) follows() (file, tool string, ok bool) {
	return strings.Cut(p.version, "#")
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

// versionOf returns the version that tag names in the form form, as v{version}. A tag that does not
// fit the form is an unfitError.
func versionOf(tag, form string) (string, error) {
	prefix, ok := strings.CutSuffix(form, "{version}")
	if !ok || strings.Contains(prefix, "{") {
		return "", fmt.Errorf("the tag form %s does not end in {version}", form)
	}
	version, ok := strings.CutPrefix(tag, prefix)
	if !ok || version == "" {
		return "", &unfitError{why: fmt.Sprintf("the tag %s does not fit the form %s", tag, form)}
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
// platform's sum. A gate held, fetched from elsewhere, or that follows a tool of mise's, stays, and
// so does one whose latest release does not fit it.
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
		if _, _, follows := p.follows(); follows {
			continue
		}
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
		if t.r.keeps(p.name, p.version, err) {
			continue
		}
		if err != nil {
			return fmt.Errorf("gate %s: %w", p.name, err)
		}
		if !t.r.ahead(p.name, p.version, version) {
			continue
		}
		sums, err := t.gateSums(ctx, p, repo, rel, version)
		if t.r.keeps(p.name, p.version, err) {
			continue
		}
		if err != nil {
			return fmt.Errorf("gate %s: %w", p.name, err)
		}
		for i, l := range p.lines {
			l.fields[1], l.fields[6] = version, sums[i]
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

// gateSums returns the sum of the gate's file in the release rel of repo, one for each of its lines.
func (t *tree) gateSums(ctx context.Context, p *gatePin, repo string, rel release, version string) ([]string, error) {
	fill := strings.NewReplacer("{tag}", rel.Tag, "{version}", version)
	sums := make([]string, 0, len(p.lines))
	for _, l := range p.lines {
		sum, err := t.gh.sum(ctx, repo, rel, path.Base(fill.Replace(l.fields[4])))
		if err != nil {
			return nil, err
		}
		sums = append(sums, sum)
	}
	return sums, nil
}

// followers refreshes the sums of each gate that follows a tool of mise's that moved, at the
// tool's new version. It runs after miseTools, which wrote that version. A tool that stayed leaves
// the gate's sums, so a file changed upstream under its tag fails .tools/run, not passes. A missing
// file fails the run, as the tool has moved and the gate has no old pin to keep.
func (t *tree) followers(ctx context.Context) error {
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
		tools, tool, ok := p.follows()
		if !ok {
			continue
		}
		i := slices.IndexFunc(t.r.moves, func(m move) bool { _, name, _ := strings.Cut(m.id, ":"); return name == tool })
		if i < 0 {
			continue
		}
		version, err := toolVersion(filepath.Join(t.root, tools), tool)
		if err != nil {
			return fmt.Errorf("gate %s: %w", p.name, err)
		}
		tag := strings.ReplaceAll(p.tag, "{version}", version)
		fill := strings.NewReplacer("{tag}", tag, "{version}", version)
		for _, l := range p.lines {
			sum, err := t.gh.download(ctx, fill.Replace(l.fields[4]))
			if err != nil {
				return fmt.Errorf("gate %s: %w", p.name, err)
			}
			l.fields[6] = sum
			lines[l.index] = strings.Join(l.fields, " ")
		}
		t.r.moves = append(t.r.moves, move{id: p.name, old: t.r.moves[i].old, new: version})
		moved = true
	}
	if !moved {
		return nil
	}
	return os.WriteFile(file, []byte(strings.Join(lines, "\n")), 0o644) //nolint:gosec // a file of the tree, which git keeps at 0644
}

// toolVersion returns the version that the [tools] of the mise file pins of tool: KEY = "VERSION",
// or the version of the table [tools.KEY].
func toolVersion(file, tool string) (string, error) {
	text, err := os.ReadFile(file) //nolint:gosec // a mise file of the tree, which the data file names
	if err != nil {
		return "", err
	}
	var c struct {
		Tools map[string]any `toml:"tools"`
	}
	if err := toml.Unmarshal(text, &c); err != nil {
		return "", fmt.Errorf("%s: %w", file, err)
	}
	switch v := c.Tools[tool].(type) {
	case string:
		return v, nil
	case map[string]any:
		if version, ok := v["version"].(string); ok {
			return version, nil
		}
	}
	return "", fmt.Errorf("%s pins no version of %s", file, tool)
}
