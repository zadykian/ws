package main

import (
	"os"
	"path/filepath"
	"strings"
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

// TestRemoveTree wants a tree with a read-only directory gone, as Go's module cache leaves its
// directories, and no error where the tree is missing.
func TestRemoveTree(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(t.TempDir(), "root-go")
	module := filepath.Join(dir, "mod", "example.com", "x@v1.0.0")
	if err := os.MkdirAll(module, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(module, "go.mod"), []byte("module example.com/x\n"), 0o400); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(module, 0o500); err != nil { //nolint:gosec // read-only, as Go leaves a module
		t.Fatal(err)
	}
	if err := removeTree(dir); err != nil {
		t.Fatalf("got %v, want the tree removed", err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Errorf("after the removal: got %v, want no tree", err)
	}
	if err := removeTree(dir); err != nil {
		t.Errorf("a missing tree: got %v, want nil", err)
	}
}

// TestEntries wants each entry's prefix to be no other's prefix, as a restore takes the newest
// entry whose key starts with it.
func TestEntries(t *testing.T) {
	t.Parallel()
	for name, e := range entries {
		for other, o := range entries {
			if name != other && strings.HasPrefix(o.prefix, e.prefix) {
				t.Errorf("%s's prefix %q starts %s's %q", name, e.prefix, other, o.prefix)
			}
		}
	}
}
