package main

import (
	"context"
	"encoding/json"
	"fmt"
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
// each side that moved, which sums the new files.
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
	for _, side := range miseSides {
		out, err := t.runMise(ctx, bin, home, side.env, side.dir, nil, "outdated", "--bump", "--json")
		if err != nil {
			return err
		}
		var tools map[string]outdated
		if err := json.Unmarshal(out, &tools); err != nil {
			return fmt.Errorf("MISE_ENV=%s mise outdated: %w", side.env, err)
		}
		moved, err := t.bumpSide(side.env, tools)
		if err != nil {
			return err
		}
		if !moved {
			continue
		}
		if _, err := t.runMise(ctx, bin, home, side.env, side.dir, []string{"MISE_LOCKED=0"}, "lock", "--platform", side.platforms); err != nil {
			return err
		}
	}
	return nil
}

// bumpSide writes each newer version of a side's tools into the role's file that pins it, and
// reports whether one moved.
func (t *tree) bumpSide(env string, tools map[string]outdated) (bool, error) {
	root, err := filepath.EvalSymlinks(t.root)
	if err != nil {
		return false, err
	}
	root, err = filepath.Abs(root)
	if err != nil {
		return false, err
	}
	names := make([]string, 0, len(tools))
	for name := range tools {
		names = append(names, name)
	}
	slices.Sort(names)
	files := map[string][]string{}
	var order []string
	for _, name := range names {
		o, id := tools[name], env+":"+name
		if _, held := holds[id]; held || o.Bump == nil || *o.Bump == o.Requested {
			continue
		}
		file, err := filepath.EvalSymlinks(o.Source.Path)
		if err != nil {
			return false, fmt.Errorf("%s: %w", id, err)
		}
		rel, err := filepath.Rel(root, file)
		if err != nil {
			return false, err
		}
		rel = filepath.ToSlash(rel)
		if ok, _ := path.Match("*/roles/*/mise."+env+".toml", rel); !ok || strings.HasPrefix(rel, "../") {
			return false, fmt.Errorf("%s is pinned in %s, which is no role's mise.%s.toml of the tree", id, file, env)
		}
		lines, ok := files[file]
		if !ok {
			text, err := os.ReadFile(file)
			if err != nil {
				return false, err
			}
			lines = strings.Split(string(text), "\n")
			order = append(order, file)
		}
		if files[file], err = bumpTool(lines, name, o.Requested, *o.Bump); err != nil {
			return false, fmt.Errorf("%s in %s: %w", id, rel, err)
		}
		t.r.moves = append(t.r.moves, move{id: id, old: o.Requested, new: *o.Bump})
	}
	for _, file := range order {
		if err := os.WriteFile(file, []byte(strings.Join(files[file], "\n")), 0o644); err != nil { //nolint:gosec // a file of the tree, which git keeps at 0644
			return false, err
		}
	}
	return len(order) > 0, nil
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
