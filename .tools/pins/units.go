package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// unitSpecs are the units' specs, which pin their downloads by version, url and sha256.
var unitSpecs = []string{"ubuntu/roles/*/units.toml.tmpl", "macos/roles/*/units.toml.tmpl"}

var (
	headerLine  = regexp.MustCompile(`^\[\[?([^\]]+)\]\]?\s*$`)
	valueLine   = regexp.MustCompile(`^(version|url) = "([^"]*)"\s*$`)
	sumsLine    = regexp.MustCompile(`^sha256 = (.*)$`)
	archesLine  = regexp.MustCompile(`^arch_names = (.*)$`)
	tableEntry  = regexp.MustCompile(`([A-Za-z0-9_]+) = "([^"]*)"`)
	releaseFile = regexp.MustCompile(`^https://github\.com/([^/]+/[^/]+)/releases/download/(v?\{version\})/([^/]+)$`)
)

// unitPin is a block of a spec that pins a download, as [KIND.NAME] or [[KIND.NAME.archive]], with
// the lines that hold its version, its url and its sums.
type unitPin struct {
	id, file     string
	version, url string
	// versionAt, urlAt and sumsAt are the indexes of their lines, -1 where the block has none.
	versionAt, urlAt, sumsAt int
	// sums are the sha256's keys and sums, in its order; sumsTable is false for a plain string.
	sums      [][2]string
	sumsTable bool
	archNames map[string]string
}

// scanSpec returns the blocks of a spec's text that pin a download, a url and a sha256 each. A
// block's ID is ROLE/KIND.NAME, and an archive's arch_names are those of its tree's block.
func scanSpec(role, file string, lines []string) []*unitPin {
	var pins []*unitPin
	archNames := map[string]map[string]string{}
	var cur *unitPin
	var key string
	done := func() {
		if cur != nil && cur.urlAt >= 0 && cur.sumsAt >= 0 {
			cur.archNames = archNames[key]
			pins = append(pins, cur)
		}
	}
	for i, line := range lines {
		if m := headerLine.FindStringSubmatch(line); m != nil {
			done()
			parts := strings.Split(m[1], ".")
			cur, key = nil, ""
			if len(parts) >= 2 {
				key = parts[0] + "." + parts[1]
				cur = &unitPin{id: role + "/" + key, file: file, versionAt: -1, urlAt: -1, sumsAt: -1}
			}
			continue
		}
		if cur == nil {
			continue
		}
		if m := valueLine.FindStringSubmatch(line); m != nil {
			if m[1] == "version" {
				cur.version, cur.versionAt = m[2], i
			} else {
				cur.url, cur.urlAt = m[2], i
			}
		} else if m := sumsLine.FindStringSubmatch(line); m != nil {
			cur.sumsAt, cur.sumsTable = i, strings.HasPrefix(m[1], "{")
			for _, e := range tableEntry.FindAllStringSubmatch(m[1], -1) {
				cur.sums = append(cur.sums, [2]string{e[1], e[2]})
			}
		} else if m := archesLine.FindStringSubmatch(line); m != nil {
			names := map[string]string{}
			for _, e := range tableEntry.FindAllStringSubmatch(m[1], -1) {
				names[e[1]] = e[2]
			}
			archNames[key] = names
		}
	}
	done()
	return pins
}

// release returns the repository, the tag's form and the file name of a pin of a GitHub release's
// file. Its tag is v{version} or {version}, and its sha256 a table by architecture.
func (p *unitPin) release() (repo, form, file string, ok bool) {
	m := releaseFile.FindStringSubmatch(p.url)
	if m == nil || p.versionAt < 0 || !p.sumsTable || len(p.sums) == 0 {
		return "", "", "", false
	}
	return m[1], m[2], m[3], true
}

// units bumps each unit's pin of a GitHub release's file to the latest release, with each
// architecture's sum. A pin held stays, and so does one whose latest release does not fit it. One of
// any other download is left to a hand.
func (t *tree) units(ctx context.Context) error {
	var files []string
	for _, glob := range unitSpecs {
		more, err := filepath.Glob(filepath.Join(t.root, glob))
		if err != nil {
			return err
		}
		files = append(files, more...)
	}
	for _, file := range files {
		if err := t.unitFile(ctx, file); err != nil {
			return err
		}
	}
	return nil
}

// unitFile bumps the pins of one spec, and writes it where one moved.
func (t *tree) unitFile(ctx context.Context, file string) error {
	text, err := os.ReadFile(file) //nolint:gosec // a spec of the tree
	if err != nil {
		return err
	}
	rel, err := filepath.Rel(t.root, file)
	if err != nil {
		return err
	}
	rel = filepath.ToSlash(rel)
	lines := strings.Split(string(text), "\n")
	moved := false
	for _, p := range scanSpec(filepath.Base(filepath.Dir(file)), rel, lines) {
		if _, held := holds[p.id]; held {
			continue
		}
		repo, form, name, ok := p.release()
		if !ok {
			t.r.unchecked = append(t.r.unchecked, pinAt{id: p.id, where: fmt.Sprintf("%s:%d", rel, p.urlAt+1)})
			continue
		}
		latest, err := t.gh.latest(ctx, repo)
		if err != nil {
			return err
		}
		version, err := versionOf(latest.Tag, form)
		if t.r.keeps(p.id, p.version, err) {
			continue
		}
		if err != nil {
			return fmt.Errorf("%s: %w", p.id, err)
		}
		if !t.r.ahead(p.id, p.version, version) {
			continue
		}
		sums, err := t.unitSums(ctx, p, repo, latest, strings.ReplaceAll(name, "{version}", version))
		if t.r.keeps(p.id, p.version, err) {
			continue
		}
		if err != nil {
			return fmt.Errorf("%s: %w", p.id, err)
		}
		for i, s := range p.sums {
			lines[p.sumsAt] = strings.Replace(lines[p.sumsAt], fmt.Sprintf("%s = %q", s[0], s[1]), fmt.Sprintf("%s = %q", s[0], sums[i]), 1)
		}
		lines[p.versionAt] = strings.Replace(lines[p.versionAt], fmt.Sprintf("%q", p.version), fmt.Sprintf("%q", version), 1)
		t.r.moves = append(t.r.moves, move{id: p.id, old: p.version, new: version})
		moved = true
	}
	if !moved {
		return nil
	}
	return os.WriteFile(file, []byte(strings.Join(lines, "\n")), 0o644) //nolint:gosec // a file of the tree, which git keeps at 0644
}

// unitSums returns the sum of the file named name in the release rel of repo, one for each of the
// pin's architectures. {arch} in name is the architecture, as the pin spells it.
func (t *tree) unitSums(ctx context.Context, p *unitPin, repo string, rel release, name string) ([]string, error) {
	sums := make([]string, 0, len(p.sums))
	for _, s := range p.sums {
		arch := s[0]
		if spelt, ok := p.archNames[arch]; ok {
			arch = spelt
		}
		sum, err := t.gh.sum(ctx, repo, rel, strings.ReplaceAll(name, "{arch}", arch))
		if err != nil {
			return nil, err
		}
		sums = append(sums, sum)
	}
	return sums, nil
}
