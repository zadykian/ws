package main

import (
	"os"
	"path/filepath"
	"testing"
)

// TestEntryKey wants a key that follows the caches' files, by path and size, and that the
// checksum database's files leave alone.
func TestEntryKey(t *testing.T) {
	t.Parallel()
	built := map[string]string{"mod/cache/download/x/@v/v1.zip": "zip", "go-build/ab/abcd-d": "data"}
	key := func(t *testing.T, files map[string]string) string {
		t.Helper()
		dir := t.TempDir()
		for name, text := range files {
			file := filepath.Join(dir, name)
			if err := os.MkdirAll(filepath.Dir(file), 0o750); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		got, err := entryKey(dir, "host-caddy-")
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	want := key(t, built)
	if len(want) != len("host-caddy-")+16 || want[:len("host-caddy-")] != "host-caddy-" {
		t.Fatalf("got the key %q, want host-caddy- and 16 hex digits", want)
	}
	withTiles := map[string]string{"mod/cache/download/sumdb/sum.golang.org/tile/8/0/1": "tile"}
	for name, text := range built {
		withTiles[name] = text
	}
	if got := key(t, withTiles); got != want {
		t.Errorf("with the checksum database's tiles: got %q, want %q", got, want)
	}
	grown := map[string]string{"go-build/ef/efgh-d": "more"}
	for name, text := range built {
		grown[name] = text
	}
	if got := key(t, grown); got == want {
		t.Errorf("with a new build's file: got the key %q again, want another", got)
	}
	if got := key(t, nil); got != "" {
		t.Errorf("an empty entry: got %q, want no key", got)
	}
	if got, err := entryKey(filepath.Join(t.TempDir(), "none"), "host-caddy-"); err != nil || got != "" {
		t.Errorf("no entry: got %q, %v; want no key", got, err)
	}
}
