package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// writeFiles writes each file of files into a new directory and returns it.
func writeFiles(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, text := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// The release's check: each line of its files and notes that holds a word, and a count last.
func TestRunFiles(t *testing.T) {
	t.Parallel()
	dir := writeFiles(t, map[string]string{
		"list": standIn, "notes.md": "fine\nThe Foo_Bar\n", "ws-linux-amd64": "\x00acmeword\x00\n\x7fELF",
		"clean": "fine\n",
	})
	list := filepath.Join(dir, "list")
	for _, c := range []struct {
		name  string
		files []string
		code  int
		want  string
	}{
		{"a hit in each of two files", []string{"ws-linux-amd64", "clean", "notes.md"}, 1,
			"ws-linux-amd64 line 1\nnotes.md line 2\nwords: 2 hits\n"},
		{"a clean file", []string{"clean"}, 0, "words: 0 hits\n"},
	} {
		var stdout, stderr bytes.Buffer
		args := append([]string{"-list", list, "-C", dir, "files"}, c.files...)
		if code := run(args, &stdout, &stderr); code != c.code || stdout.String() != c.want {
			t.Errorf("%s: got %d and %q, want %d and %q", c.name, code, stdout.String(), c.code, c.want)
		}
	}
}

// The hooks pass on a machine that keeps no list. The job and the release fail on one that holds
// no word, as an empty secret would pass every text.
func TestRunList(t *testing.T) {
	t.Parallel()
	dir := writeFiles(t, map[string]string{"empty": "# a comment\n\n", "msg": "acmeword\n"})
	missing, empty := filepath.Join(dir, "missing"), filepath.Join(dir, "empty")
	for _, c := range []struct {
		name string
		args []string
		code int
	}{
		{"a hook's mode, no list", []string{"-list", missing, "-C", dir, "message", "msg"}, 0},
		{"a hook's mode, an empty list", []string{"-list", empty, "-C", dir, "message", "msg"}, 0},
		{"the files, no list", []string{"-list", missing, "-C", dir, "files", "msg"}, 2},
		{"the files, an empty list", []string{"-list", empty, "-C", dir, "files", "msg"}, 2},
		{"an issue, an empty list", []string{"-list", empty, "issue", "event"}, 2},
	} {
		var stdout, stderr bytes.Buffer
		if code := run(c.args, &stdout, &stderr); code != c.code {
			t.Errorf("%s: got %d and %q, want %d", c.name, code, stderr.String(), c.code)
		}
	}
}

func TestRunRefusesAWrongMode(t *testing.T) {
	t.Parallel()
	list := filepath.Join(writeFiles(t, map[string]string{"list": standIn}), "list")
	for _, args := range [][]string{
		{"-list", list}, {"-list", list, "nomode"}, {"-list", list, "staged", "extra"},
		{"-list", list, "message"}, {"-list", list, "files"}, {"-nosuchflag"},
	} {
		var stdout, stderr bytes.Buffer
		if code := run(args, &stdout, &stderr); code != 2 || stderr.Len() == 0 {
			t.Errorf("%q: got %d and %q, want 2 and an error", args, code, stderr.String())
		}
	}
}
