package main

import (
	"os"
	"path/filepath"
	"testing"
)

// writeTree writes each file of files, by its path from the root, into a temp root, and returns
// the root. A test's tree pins fake versions, so that a bump of the real tree fails no test.
func writeTree(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for name, text := range files {
		file := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(file), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return root
}
