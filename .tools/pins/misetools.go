package main

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// outdated is an entry of mise outdated --bump --json: the pin, the newest version or null where
// the pin is the newest, and the config that pins it.
type outdated struct {
	Requested string  `json:"requested"`
	Bump      *string `json:"bump"`
	Source    struct {
		Path string `json:"path"`
	} `json:"source"`
}

// miseTools bumps each side's tools to their newest versions in the roles' mise files, then locks
// each side that moved, which sums the new files. Every side reports before a file changes, so
// that each side that loads a shared file finds its bump and locks.
func (t *tree) miseTools(ctx context.Context) error {
	home, err := os.MkdirTemp("", "pins-mise-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(home) }()
	bin := t.miseBin
	if bin == "" {
		if bin, err = t.fetchMise(ctx, home); err != nil {
			return err
		}
	}
	reports := make([]map[string]outdated, len(miseSides))
	for i, side := range miseSides {
		out, err := t.runMise(ctx, bin, home, side.env, side.dir, nil, "outdated", "--bump", "--json")
		if err != nil {
			return err
		}
		if err := json.Unmarshal(out, &reports[i]); err != nil {
			return fmt.Errorf("MISE_ENV=%s mise outdated: %w", side.env, err)
		}
	}
	moved, err := t.bumpSides(reports)
	if err != nil {
		return err
	}
	for _, side := range miseSides {
		if !moved[side.env] {
			continue
		}
		if _, err := t.runMise(ctx, bin, home, side.env, side.dir, []string{"MISE_LOCKED=0"}, "lock", "--platform", side.platforms); err != nil {
			return err
		}
	}
	return nil
}

// sidePin is a tool as one side reports it: its pin ID, the side, the file that mise loaded, and
// the newest version.
type sidePin struct{ id, env, source, newest string }

// filePin is a tool of one real file, its pin there, and each side that reports it.
type filePin struct {
	file, name, requested string
	sides                 []sidePin
}

// bumpSides writes each newer version of the sides' tools into the real file that pins it, once
// where sides share the file, and returns the sides whose tools moved. Sides that find different
// newest versions of one pin fail the run, and a hold of any side leaves the pin.
func (t *tree) bumpSides(reports []map[string]outdated) (map[string]bool, error) {
	root, err := filepath.EvalSymlinks(t.root)
	if err != nil {
		return nil, err
	}
	root, err = filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	pins, err := filePins(reports)
	if err != nil {
		return nil, err
	}
	files := map[string][]string{}
	var written []string
	moved := map[string]bool{}
	for _, p := range pins {
		bump, err := p.bump()
		if err != nil {
			return nil, err
		}
		if bump == "" {
			continue
		}
		for _, s := range p.sides {
			if err := roleFile(root, s, p.file); err != nil {
				return nil, err
			}
		}
		lines, ok := files[p.file]
		if !ok {
			text, err := os.ReadFile(p.file)
			if err != nil {
				return nil, err
			}
			lines = strings.Split(string(text), "\n")
			written = append(written, p.file)
		}
		if files[p.file], err = bumpTool(lines, p.name, p.requested, bump); err != nil {
			return nil, fmt.Errorf("%s in %s: %w", p.sides[0].id, p.file, err)
		}
		for _, s := range p.sides {
			t.r.moves = append(t.r.moves, move{id: s.id, old: p.requested, new: bump})
			moved[s.env] = true
		}
	}
	for _, file := range written {
		if err := os.WriteFile(file, []byte(strings.Join(files[file], "\n")), 0o644); err != nil { //nolint:gosec // a file of the tree, which git keeps at 0644
			return nil, err
		}
	}
	return moved, nil
}

// filePins gathers the sides' reports by the real file and the tool, in the order of the sides
// and then of the tools' names.
func filePins(reports []map[string]outdated) ([]*filePin, error) {
	byFile := map[[2]string]*filePin{}
	var pins []*filePin
	for i, side := range miseSides {
		for _, name := range slices.Sorted(maps.Keys(reports[i])) {
			o, id := reports[i][name], side.env+":"+name
			file, err := filepath.EvalSymlinks(o.Source.Path)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", id, err)
			}
			p, ok := byFile[[2]string{file, name}]
			if !ok {
				p = &filePin{file: file, name: name, requested: o.Requested}
				byFile[[2]string{file, name}] = p
				pins = append(pins, p)
			}
			newest := o.Requested
			if o.Bump != nil {
				newest = *o.Bump
			}
			p.sides = append(p.sides, sidePin{id: id, env: side.env, source: o.Source.Path, newest: newest})
		}
	}
	return pins, nil
}

// bump returns the version that each side finds newest, or "" where a side holds the pin or the
// pin is the newest. Sides that find different versions fail it, as one file pins one for each.
func (p *filePin) bump() (string, error) {
	if slices.ContainsFunc(p.sides, func(s sidePin) bool { _, held := holds[s.id]; return held }) {
		return "", nil
	}
	first := p.sides[0]
	for _, s := range p.sides[1:] {
		if s.newest != first.newest {
			return "", fmt.Errorf("%s finds %s the newest and %s finds %s, of the one pin in %s", first.id, first.newest, s.id, s.newest, p.file)
		}
	}
	if first.newest == p.requested {
		return "", nil
	}
	return first.newest, nil
}

// roleFile fails a side's pin outside a role's mise.toml or mise.ENV.toml, as mise loaded it
// through the side's link. It fails a role's file that leads elsewhere too. A plain mise.toml
// alone may link, and to internal/PKG/tools.toml alone.
func roleFile(root string, s sidePin, file string) error {
	dir, err := filepath.EvalSymlinks(filepath.Dir(s.source))
	if err != nil {
		return fmt.Errorf("%s: %w", s.id, err)
	}
	role, err := filepath.Rel(root, filepath.Join(dir, filepath.Base(s.source)))
	if err != nil {
		return err
	}
	target, err := filepath.Rel(root, file)
	if err != nil {
		return err
	}
	role, target = filepath.ToSlash(role), filepath.ToSlash(target)
	plain, _ := path.Match("*/roles/*/mise.toml", role)
	own, _ := path.Match("*/roles/*/mise."+s.env+".toml", role)
	shared, _ := path.Match("internal/*/tools.toml", target)
	switch {
	case !plain && !own || strings.HasPrefix(role, "../"):
		return fmt.Errorf("%s is pinned in %s, which is no role's mise.toml or mise.%s.toml of the tree", s.id, s.source, s.env)
	case target == role, plain && shared:
		return nil
	}
	return fmt.Errorf("%s is pinned in %s, which links to %s: a role's mise.toml may link to internal/PKG/tools.toml alone", s.id, role, target)
}

var tomlHeader = regexp.MustCompile(`^\s*\[`)

// bumpTool rewrites a tool's pin in [tools]: KEY = "OLD", KEY bare or quoted, or the version line
// of the table [tools."KEY"].
func bumpTool(lines []string, name, old, bump string) ([]string, error) {
	keys := []string{name, fmt.Sprintf("%q", name)}
	pin := regexp.MustCompile(`^\s*(` + regexp.QuoteMeta(keys[0]) + `|` + regexp.QuoteMeta(keys[1]) + `)\s*=\s*"` + regexp.QuoteMeta(old) + `"`)
	version := regexp.MustCompile(`^\s*version\s*=\s*"` + regexp.QuoteMeta(old) + `"`)
	section := ""
	for i, line := range lines {
		if tomlHeader.MatchString(line) {
			section = strings.TrimSpace(line)
			continue
		}
		switch {
		case section == "[tools]" && pin.MatchString(line):
			lines[i] = replacePin(line, pin.FindString(line), old, bump)
			return lines, nil
		case slices.Contains([]string{"[tools." + keys[0] + "]", "[tools." + keys[1] + "]"}, section) && version.MatchString(line):
			lines[i] = replacePin(line, version.FindString(line), old, bump)
			return lines, nil
		}
	}
	return nil, fmt.Errorf("[tools] pins no %s at %s", name, old)
}

// replacePin replaces the quoted old at the end of the line's match with the quoted bump.
func replacePin(line, match, old, bump string) string {
	return strings.TrimSuffix(match, `"`+old+`"`) + `"` + bump + `"` + line[len(match):]
}
