package cli

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/pelletier/go-toml/v2"
)

// macLocks are the locks that `mise lock` writes beside the Mac's link, by the role file that each
// locks. The plain mise.toml's pins go in mise.lock, and each env's own in mise.ENV.lock.
var macLocks = map[string]string{"mise.toml": "../mise/mise.lock", macRoleFile: macLock, appsFile: "../mise/mise.apps.lock"}

// TestMacLockHoldsEachTool keeps each of the Mac's locks beside its tools. The bootstrap runs with
// the tree's setting locked: it refuses a tool that the lock lacks, and installs one by its url and
// checksum alone. A go: tool builds through Go's checksum database. So no tool goes in unchecked.
// An entry that no role pins is stale, and so is a lock whose files pin nothing, as mise leaves it.
func TestMacLockHoldsEachTool(t *testing.T) {
	t.Parallel()
	for name, path := range macLocks {
		files, err := filepath.Glob(macRolesDir + "/*/" + name)
		if err != nil {
			t.Fatal(err)
		}
		pinned := macPins(t, files)
		text, err := os.ReadFile(path) //nolint:gosec // a lock of the tree, named above
		if len(pinned) == 0 {
			if !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("no role's %s pins a tool, so mise writes no %s: remove it (%v)", name, path, err)
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		var lock struct {
			Tools map[string][]map[string]any `toml:"tools"`
		}
		if err := toml.Unmarshal(text, &lock); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		for tool, pin := range pinned {
			i := slices.IndexFunc(lock.Tools[tool], func(e map[string]any) bool { return e["version"] == pin.version })
			if i < 0 {
				t.Errorf("%s: %s %s is not in %s: run mise lock for macos-arm64", pin.file, tool, pin.version, path)
				continue
			}
			if strings.HasPrefix(tool, "go:") {
				continue // go install builds it, checked by Go's checksum database: no url to pin
			}
			mac, _ := lock.Tools[tool][i]["platforms.macos-arm64"].(map[string]any)
			url, _ := mac["url"].(string)
			sum, _ := mac["checksum"].(string)
			if !strings.HasPrefix(url, "https://") || !strings.HasPrefix(sum, "sha256:") {
				t.Errorf("%s: the lock's %s %s lacks a url and a sha256 for macos-arm64: %v", pin.file, tool, pin.version, mac)
			}
		}
		for tool := range lock.Tools {
			if _, ok := pinned[tool]; !ok {
				t.Errorf("%s holds %s, which no role pins: run mise lock for macos-arm64", path, tool)
			}
		}
	}
	if pins := macPins(t, macMiseFiles(t)); len(pins) == 0 {
		t.Error("no role of the Mac's names a tool, want gh at least")
	}
}

// macPin is a tool's version and the file that pins it.
type macPin struct{ version, file string }

// macPins returns the pins of [tools] in files, by tool.
func macPins(t *testing.T, files []string) map[string]macPin {
	pins := map[string]macPin{}
	for _, f := range files {
		text, err := os.ReadFile(f) //nolint:gosec // a file of the tree, found by the test
		if err != nil {
			t.Fatal(err)
		}
		var c struct {
			// Tools holds a version, or a table with one and the tool's options.
			Tools map[string]any `toml:"tools"`
		}
		if err := toml.Unmarshal(text, &c); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		for name, pin := range c.Tools {
			version, _ := pin.(string)
			if table, ok := pin.(map[string]any); ok {
				version, _ = table["version"].(string)
			}
			pins[name] = macPin{version, f}
		}
	}
	return pins
}
