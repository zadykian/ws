package cmd

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/pelletier/go-toml/v2"
)

// toolFiles are the roles' mise files of both sides, whose [tools] pin each tool's version. A
// role's plain mise.toml links a shared file, which the test reads once, by its real path.
var toolFiles = []string{"../ubuntu/roles/*/mise*.toml", "../macos/roles/*/mise*.toml"}

// sharedFile is the real path of a file of the [tools] that the sides share.
const sharedFile = "../internal/*/tools.toml"

// realPins returns the version that each real file of the roles pins, by tool and by file.
func realPins(t *testing.T) map[string]map[string]string {
	pins := map[string]map[string]string{}
	for _, glob := range toolFiles {
		files, err := filepath.Glob(glob)
		if err != nil || len(files) == 0 {
			t.Fatalf("%s matches %q, %v; want the roles' files", glob, files, err)
		}
		for _, f := range files {
			if f, err = filepath.EvalSymlinks(f); err != nil {
				t.Fatal(err)
			}
			text, err := os.ReadFile(f)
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
					pins[tool] = map[string]string{}
				}
				pins[tool][f] = version
			}
		}
	}
	return pins
}

// A tool of a shared file sits in no other file, so that its bump moves every side that installs
// it. A tool that both sides pin apart runs one version on each, so that one config, such as
// starship's, meets one program.
func TestEachToolSitsInOneRealFileOrOneVersion(t *testing.T) {
	for tool, files := range realPins(t) {
		names := slices.Sorted(maps.Keys(files))
		if len(names) < 2 {
			continue
		}
		if shared := slices.IndexFunc(names, func(f string) bool { ok, _ := filepath.Match(sharedFile, f); return ok }); shared >= 0 {
			t.Errorf("%s sits in the shared %s and in %q: pin it there alone", tool, names[shared], slices.Delete(slices.Clone(names), shared, shared+1))
			continue
		}
		if versions := slices.Compact(slices.Sorted(maps.Values(files))); len(versions) > 1 {
			t.Errorf("%s is pinned at %q in %q, want one version on both sides", tool, versions, names)
		}
	}
}
