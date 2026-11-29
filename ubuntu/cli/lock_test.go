package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"testing"

	"github.com/pelletier/go-toml/v2"
)

// sideLocks are the locks that `mise lock` writes for each side's env, beside the side's link.
var sideLocks = map[string]string{"guest": "../guest/mise/mise.guest.lock", "host": "../host/mise/mise.host.lock"}

// pinnedTools returns the version that each role's [tools] of the side's file pins, by tool. It
// fails the test on a tool that two files of one env pin, as mise would keep one with no error.
func pinnedTools(t *testing.T, side string) map[string]string {
	files, err := filepath.Glob(rolesDir + "/*/mise." + side + ".toml")
	if err != nil {
		t.Fatal(err)
	}
	pins, by := map[string]string{}, map[string]string{}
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
			if other, ok := by[tool]; ok {
				t.Errorf("%s pins %s, which %s pins too", f, tool, other)
			}
			version, _ := v.(string)
			if table, ok := v.(map[string]any); ok {
				version, _ = table["version"].(string)
			}
			if version == "" {
				t.Errorf("%s pins no version of %s: %v", f, tool, v)
			}
			pins[tool], by[tool] = version, f
		}
	}
	return pins
}

// Each side's lock holds each tool that a role of the side pins, at its version, and no other. So
// the tree's locked = true installs every pin, and a tool's removal takes its entry too. Each role's
// own test checks its tools' sums.
func TestSideLocksHoldEachPinnedTool(t *testing.T) {
	for side, path := range sideLocks {
		text, err := os.ReadFile(path) //nolint:gosec // a lock of the tree
		if err != nil {
			t.Fatal(err)
		}
		var lock struct {
			Tools map[string][]struct {
				Version string `toml:"version"`
			} `toml:"tools"`
		}
		if err := toml.Unmarshal(text, &lock); err != nil {
			t.Fatal(err)
		}
		pins := pinnedTools(t, side)
		if len(pins) == 0 {
			t.Fatalf("no role of the %s pins a tool", side)
		}
		for tool, version := range pins {
			entries := lock.Tools[tool]
			if len(entries) != 1 || entries[0].Version != version {
				t.Errorf("%s: %s: the lock holds %v, want one entry at %s", side, tool, entries, version)
			}
		}
		for tool := range lock.Tools {
			if _, ok := pins[tool]; !ok {
				t.Errorf("%s: the lock holds %s, which no role pins", side, tool)
			}
		}
	}
}

// toolEntry is a tool's text in a lock, from its [[tools."NAME"]] to the next tool's.
var toolEntry = regexp.MustCompile(`(?ms)^\[\[tools\."([^"]+)"\]\]\n.*?(?:\n\n|\z)(?:\[tools\."[^"]+"\.[^\n]*\n.*?(?:\n\n|\z))*`)

// The host's lock is the guest's header and the guest's entry of each tool that the host pins, byte
// for byte. No mise lock runs for the host here, and one on a real host gives the same file.
func TestHostLockIsTheGuestsEntries(t *testing.T) {
	guest, err := os.ReadFile(sideLocks["guest"])
	if err != nil {
		t.Fatal(err)
	}
	host, err := os.ReadFile(sideLocks["host"])
	if err != nil {
		t.Fatal(err)
	}
	entries := map[string][]byte{}
	for _, m := range toolEntry.FindAllSubmatch(guest, -1) {
		entries[string(m[1])] = bytes.TrimRight(m[0], "\n")
	}
	header, _, found := bytes.Cut(guest, []byte("[[tools."))
	if !found {
		t.Fatalf("%s holds no tool", sideLocks["guest"])
	}
	want := slices.Clone(header)
	for tool := range pinnedTools(t, "host") {
		want = append(append(want, entries[tool]...), "\n\n"...)
	}
	if want = append(bytes.TrimRight(want, "\n"), '\n'); !bytes.Equal(host, want) {
		t.Errorf("%s differs from the guest's entries of the host's tools:\n%s\nwant\n%s", sideLocks["host"], host, want)
	}
}
