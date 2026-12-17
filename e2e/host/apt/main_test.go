package main

import (
	"os"
	"path/filepath"
	"testing"
)

// TestEntryKey wants the key that find, sort and sha256sum give the same entry, as the job's shell
// keyed its saves, so that a save stays where nothing changed.
func TestEntryKey(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"no part", nil, ""},
		{"parts with no package", map[string]string{"archives/lock": "", "store/deb/b.txt": "b"}, ""},
		{"the packages of both parts, by path and size", map[string]string{
			"store/deb/b.deb": "bbbbb", "archives/a.deb": "aaa", "archives/partial/c.txt": "c",
		}, "host-apt-316ba66f9fb8318e"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			for name, text := range c.files {
				path := filepath.Join(dir, name)
				if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			got, err := entryKey(dir)
			if err != nil {
				t.Fatal(err)
			}
			if got != c.want {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}
