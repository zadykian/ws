package cmd

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/pelletier/go-toml/v2"
)

// toolFiles are the roles' mise files of both sides, whose [tools] pin each tool's version.
var toolFiles = []string{"../ubuntu/roles/*/mise.*.toml", "../macos/roles/*/mise.macos.toml"}

// A tool that both sides install runs one version on each, so that one config, such as starship's,
// meets one program. A bump of one side's pin alone fails here.
func TestBothSidesPinOneVersionOfATool(t *testing.T) {
	pins := map[string]map[string][]string{} // tool, version, files
	for _, glob := range toolFiles {
		files, err := filepath.Glob(glob)
		if err != nil || len(files) == 0 {
			t.Fatalf("%s matches %q, %v; want the roles' files", glob, files, err)
		}
		for _, f := range files {
			text, err := os.ReadFile(f) //nolint:gosec // a role's mise file of the tree, found by the glob
			if err != nil {
				t.Fatal(err)
			}
			var c struct {
				// Tools holds a version, or a table with one.
				Tools map[string]any `toml:"tools"`
			}
			if err := toml.Unmarshal(text, &c); err != nil {
				t.Fatalf("%s: %v", f, err)
			}
			for tool, v := range c.Tools {
				version, _ := v.(string)
				if table, ok := v.(map[string]any); ok {
					version, _ = table["version"].(string)
				}
				if pins[tool] == nil {
					pins[tool] = map[string][]string{}
				}
				pins[tool][version] = append(pins[tool][version], f)
			}
		}
	}
	for tool, versions := range pins {
		if len(versions) > 1 {
			for _, v := range slices.Sorted(maps.Keys(versions)) {
				t.Errorf("%s at %q in %q", tool, v, versions[v])
			}
			t.Errorf("%s is pinned at %d versions, want one on both sides", tool, len(versions))
		}
	}
}
