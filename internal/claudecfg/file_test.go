package claudecfg

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// shPass runs the write's command by the real sh, as the owner's Pass does, with in as its stdin,
// or the data where in is nil.
func shPass(in io.Reader) func(context.Context, []byte, string, ...string) error {
	return func(ctx context.Context, data []byte, name string, args ...string) error {
		cmd := exec.CommandContext(ctx, name, args...) //nolint:gosec // WriteCommand's own sh, as a machine runs it
		cmd.Env = []string{"PATH=/usr/bin:/bin"}
		cmd.Stdin = bytes.NewReader(data)
		if in != nil {
			cmd.Stdin = in
		}
		if out, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("%w: %s", err, out)
		}
		return nil
	}
}

// writeIn writes data as the settings file of home, by the real sh.
func writeIn(home string, data []byte, in io.Reader) error {
	f := File{M: effecttest.NewMachine(), Home: home, Pass: shPass(in)}
	return WriteFile{F: f, Data: data}.Apply(context.Background())
}

// mustFile reads a file whole, with its mode.
func mustFile(t *testing.T, path string) (string, os.FileMode) {
	data, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data), info.Mode().Perm()
}

// dirHolds fails the test where dir holds other names than want: the write leaves no temp file.
func dirHolds(t *testing.T, dir string, want ...string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	if fmt.Sprint(names) != fmt.Sprint(want) {
		t.Errorf("%s holds %q, want %q", dir, names, want)
	}
}

// A new file and its missing ~/.claude are made at claude's modes.
func TestWriteMakesTheFileAndItsDirectory(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	if err := writeIn(home, []byte("{}\n"), nil); err != nil {
		t.Fatal(err)
	}
	if data, mode := mustFile(t, home+"/.claude/settings.json"); data != "{}\n" || mode != 0o644 {
		t.Errorf("file %q at %v, want {} at 0644", data, mode)
	}
	if info, err := os.Stat(home + "/.claude"); err != nil || info.Mode().Perm() != 0o755 {
		t.Errorf("~/.claude: %v %v, want 0755", info, err)
	}
	dirHolds(t, home+"/.claude", "settings.json")
}

// A file is replaced whole and keeps its own mode.
func TestWriteReplacesTheFileAndKeepsItsMode(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	path := home + "/.claude/settings.json"
	if err := os.Mkdir(home+"/.claude", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"theme":"light","hooks":{}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := writeIn(home, []byte("{\"a\": 1}\n"), nil); err != nil {
		t.Fatal(err)
	}
	if data, mode := mustFile(t, path); data != "{\"a\": 1}\n" || mode != 0o600 {
		t.Errorf("file %q at %v, want the new data at 0600", data, mode)
	}
	dirHolds(t, home+"/.claude", "settings.json")
}

// A write through a link, relative or not, writes the file it names and keeps each link.
func TestWriteKeepsALinkToAFile(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	if err := os.MkdirAll(home+"/dotfiles/claude", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(home+"/.claude", 0o700); err != nil {
		t.Fatal(err)
	}
	named := home + "/dotfiles/claude/settings.json"
	if err := os.WriteFile(named, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	links := map[string]string{home + "/dotfiles/settings.json": named, home + "/.claude/settings.json": "../dotfiles/settings.json"}
	for link, target := range links {
		if err := os.Symlink(target, link); err != nil {
			t.Fatal(err)
		}
	}
	if err := writeIn(home, []byte("{\"a\": 1}\n"), nil); err != nil {
		t.Fatal(err)
	}
	for link, target := range links {
		if got, err := os.Readlink(link); err != nil || got != target {
			t.Errorf("%s links to %q (%v), want %q", link, got, err, target)
		}
	}
	if data, mode := mustFile(t, named); data != "{\"a\": 1}\n" || mode != 0o600 {
		t.Errorf("file %q at %v, want the new data at 0600", data, mode)
	}
	dirHolds(t, home+"/dotfiles/claude", "settings.json")
}

// A write whose input fails leaves the old file whole, and no temp file beside it.
func TestAFailedWriteKeepsTheOldFile(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	path := home + "/.claude/settings.json"
	if err := os.Mkdir(home+"/.claude", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"theme":"light"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	// A directory as stdin fails cat's read, as a full disk would fail its write.
	dir, err := os.Open(filepath.Clean(home))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = dir.Close() })
	if err := writeIn(home, []byte("{}\n"), dir); err == nil {
		t.Fatal("the write passed")
	}
	if data, _ := mustFile(t, path); data != `{"theme":"light"}` {
		t.Errorf("file %q, want the old data", data)
	}
	dirHolds(t, home+"/.claude", "settings.json")
}

// A write whose input ends early, as where ws is killed before it sends the data whole, leaves the
// old file whole, and no temp file beside it.
func TestAShortWriteKeepsTheOldFile(t *testing.T) {
	t.Parallel()
	for _, in := range []string{"", `{"a"`} {
		home := t.TempDir()
		path := home + "/.claude/settings.json"
		if err := os.Mkdir(home+"/.claude", 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(`{"theme":"light"}`), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := writeIn(home, []byte("{\"a\": 1}\n"), strings.NewReader(in)); err == nil {
			t.Errorf("input %q: the write passed", in)
		}
		if data, _ := mustFile(t, path); data != `{"theme":"light"}` {
			t.Errorf("input %q: file %q, want the old data", in, data)
		}
		dirHolds(t, home+"/.claude", "settings.json")
	}
}
