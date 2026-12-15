package claudecfgtest

import (
	"maps"
	"os"
	"path/filepath"
	"testing"

	"github.com/pelletier/go-toml/v2"
)

// sources is where a role's mise file finds the shared files, from the role's directory.
const sources = "../../../internal/claudecfg/files/"

// entries are claude's three: the held keys over a value set by hand, then the choices where the
// settings lack them. The third links the rules that every session loads.
var entries = map[string]map[string]any{
	"~/.claude/settings.json/held":    {"source": sources + "settings/held.json", "template": "tera", "merge": true},
	"~/.claude/settings.json/choices": {"source": sources + "settings/choices.json", "merge": "missing"},
	"~/.claude/rules/ws.md":           {"source": sources + "rules/ws.md", "mode": "symlink"},
}

// Dotfiles fails the test where the mise file f lacks one of claude's [dotfiles] entries, or holds
// another. Each source must reach the shared file from linked, the role's
// directory through its side's conf.d link, unclean, as mise reads it and the kernel resolves it.
func Dotfiles(t *testing.T, f, linked string) {
	text, err := os.ReadFile(f) //nolint:gosec // a mise file of the tree, which the test names
	if err != nil {
		t.Fatal(err)
	}
	var c struct {
		Dotfiles map[string]map[string]any `toml:"dotfiles"`
	}
	if err := toml.Unmarshal(text, &c); err != nil {
		t.Fatalf("%s: %v", f, err)
	}
	if !maps.EqualFunc(c.Dotfiles, entries, maps.Equal) {
		t.Errorf("%s: [dotfiles] = %v, want %v", f, c.Dotfiles, entries)
	}
	for target, entry := range entries {
		source, _ := entry["source"].(string)
		through, err := os.Stat(linked + "/" + source)
		if err != nil {
			t.Errorf("%s: [dotfiles.%q] through %s: %v", f, target, linked, err)
			continue
		}
		shared, err := os.Stat(filepath.Join(filepath.Dir(f), source))
		if err != nil || !os.SameFile(through, shared) {
			t.Errorf("%s: [dotfiles.%q] reaches another file through %s: %v", f, target, linked, err)
		}
	}
}
