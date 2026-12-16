package cli

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/pelletier/go-toml/v2"
)

// sideLocks are the locks that `mise lock` writes beside each side's link, by the role file that
// each locks. The plain mise.toml's pins go in mise.lock, and the env's own in mise.ENV.lock.
var sideLocks = map[string]map[string]string{
	"guest": {"mise.toml": "../guest/mise/mise.lock", "mise.guest.toml": "../guest/mise/mise.guest.lock"},
	"host":  {"mise.toml": "../host/mise/mise.lock", "mise.host.toml": "../host/mise/mise.host.lock"},
}

// pinnedTools returns the version that each role's [tools] of the file name pins, by tool. It
// fails the test on a tool that two roles' files pin, as mise would keep one with no error.
func pinnedTools(t *testing.T, name string) map[string]string {
	files, err := filepath.Glob(rolesDir + "/*/" + name)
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

// Each lock holds each tool that its roles' files pin, at its version, and no other. So the
// tree's locked = true installs every pin, and a tool's removal takes its entry too. Where the
// files pin nothing, mise writes no lock and leaves an old one as it stands, so none may be there.
// Each role's own test checks its tools' sums.
func TestSideLocksHoldEachPinnedTool(t *testing.T) {
	t.Parallel()
	for side, locks := range sideLocks {
		for name, path := range locks {
			pins := pinnedTools(t, name)
			text, err := os.ReadFile(path) //nolint:gosec // a lock of the tree
			if len(pins) == 0 {
				if !errors.Is(err, fs.ErrNotExist) {
					t.Errorf("%s: no role's %s pins a tool, so mise writes no %s: remove it (%v)", side, name, path, err)
				}
				continue
			}
			if err != nil {
				t.Fatal(err)
			}
			var lock struct {
				Tools map[string][]struct {
					Version string `toml:"version"`
				} `toml:"tools"`
			}
			if err := toml.Unmarshal(text, &lock); err != nil {
				t.Fatalf("%s: %v", path, err)
			}
			for tool, version := range pins {
				entries := lock.Tools[tool]
				if len(entries) != 1 || entries[0].Version != version {
					t.Errorf("%s: %s: the lock holds %v, want one entry at %s", path, tool, entries, version)
				}
			}
			for tool := range lock.Tools {
				if _, ok := pins[tool]; !ok {
					t.Errorf("%s holds %s, which no role's %s pins", path, tool, name)
				}
			}
		}
	}
}

// toolEntry is a tool's text in a lock, from its [[tools."NAME"]] to the next tool's.
var toolEntry = regexp.MustCompile(`(?ms)^\[\[tools\."([^"]+)"\]\]\n.*?(?:\n\n|\z)(?:\[tools\."[^"]+"\.[^\n]*\n.*?(?:\n\n|\z))*`)

// The host's lock of the plain files is the guest's, byte for byte, as both sides load every
// role's mise.toml. The host's own lock opens with the guest's header, and a tool that both env
// files pin has one entry in both. No mise lock runs for the host here, and one on a real host
// gives the same.
func TestHostLockMatchesTheGuests(t *testing.T) {
	t.Parallel()
	read := func(path string) []byte {
		text, err := os.ReadFile(path) //nolint:gosec // a lock of the tree
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			t.Fatal(err)
		}
		return text
	}
	plain := map[string][]byte{}
	for side, locks := range sideLocks {
		plain[side] = read(locks["mise.toml"])
	}
	if !bytes.Equal(plain["host"], plain["guest"]) {
		t.Errorf("%s differs from %s: lock both sides", sideLocks["host"]["mise.toml"], sideLocks["guest"]["mise.toml"])
	}
	host, guest := read(sideLocks["host"]["mise.host.toml"]), read(sideLocks["guest"]["mise.guest.toml"])
	if host == nil || guest == nil {
		return
	}
	entries := map[string]map[string][]byte{}
	for side, text := range map[string][]byte{"host": host, "guest": guest} {
		entries[side] = map[string][]byte{}
		for _, m := range toolEntry.FindAllSubmatch(text, -1) {
			entries[side][string(m[1])] = bytes.TrimRight(m[0], "\n")
		}
	}
	header, _, found := bytes.Cut(guest, []byte("[[tools."))
	if !found || !bytes.HasPrefix(host, header) {
		t.Errorf("%s does not open with the guest's header %q", sideLocks["host"]["mise.host.toml"], header)
	}
	for tool, entry := range entries["host"] {
		if g, both := entries["guest"][tool]; both && !bytes.Equal(g, entry) {
			t.Errorf("%s: the host's entry differs from the guest's:\n%s\nwant\n%s", tool, entry, g)
		}
	}
}
