package claudecfgtest

import (
	"maps"
	"os"
	"path/filepath"
	"testing"

	"github.com/pelletier/go-toml/v2"
)

// sources is where a role's mise file finds the shared files, from the role's directory.
const sources = "../../../internal/claudecfg/files/settings/"

// mergeEntries are the two entries on claude's settings: the held keys over a value set by hand,
// then the choices where the file lacks them.
var mergeEntries = map[string]map[string]any{
	"~/.claude/settings.json/held":    {"source": sources + "held.json", "template": "tera", "merge": true},
	"~/.claude/settings.json/choices": {"source": sources + "choices.json", "merge": "missing"},
}

// MergeEntries fails the test where the mise file f lacks the two entries on claude's settings,
// or holds another [dotfiles] entry. Each source must reach the shared file from linked, the role's
// directory through its side's conf.d link, unclean, as mise reads it and the kernel resolves it.
func MergeEntries(t *testing.T, f, linked string) {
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
	if !maps.EqualFunc(c.Dotfiles, mergeEntries, maps.Equal) {
		t.Errorf("%s: [dotfiles] = %v, want %v", f, c.Dotfiles, mergeEntries)
	}
	for target, entry := range mergeEntries {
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
