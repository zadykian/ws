package cmd

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/pelletier/go-toml/v2"
)

// toolFiles are the roles' mise files of both sides, whose [tools] pin each tool's version. A
// role's plain mise.toml links a shared file, which the test reads once, by its real path.
var toolFiles = []string{"../ubuntu/roles/*/mise*.toml", "../macos/roles/*/mise*.toml"}

// realFiles returns the real files of the roles that pin each tool, by tool.
func realFiles(t *testing.T) map[string][]string {
	files := map[string][]string{}
	seen := map[string]bool{}
	for _, glob := range toolFiles {
		links, err := filepath.Glob(glob)
		if err != nil || len(links) == 0 {
			t.Fatalf("%s matches %q, %v; want the roles' files", glob, links, err)
		}
		for _, f := range links {
			if f, err = filepath.EvalSymlinks(f); err != nil {
				t.Fatal(err)
			}
			if seen[f] {
				continue
			}
			seen[f] = true
			text, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			var c struct {
				Tools map[string]any `toml:"tools"`
			}
			if err := toml.Unmarshal(text, &c); err != nil {
				t.Fatalf("%s: %v", f, err)
			}
			for tool := range c.Tools {
				files[tool] = append(files[tool], f)
			}
		}
	}
	return files
}

// Each tool sits in one real file: its side's own, or a shared file that each side's role links.
// So a bump moves every side that installs it, and one config, such as starship's, meets one
// program.
func TestEachToolSitsInOneRealFile(t *testing.T) {
	t.Parallel()
	for tool, files := range realFiles(t) {
		if len(files) > 1 {
			slices.Sort(files)
			t.Errorf("%s is pinned in each of %q: pin it once, in a file of internal/ that the roles link", tool, files)
		}
	}
}
