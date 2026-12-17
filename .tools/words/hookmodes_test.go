package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestStagedNamesAnAddedLineByItsFileAndNumber(t *testing.T) {
	t.Parallel()
	r := newRepo(t)
	r.commit("f.txt", "one\ntwo\nthree\n", "base")
	r.write("f.txt", "one\nAn_AcmeWord\nthree\nfour foo_bar\n")
	r.write("g.txt", "clean\n")
	c, out := r.checker()
	n, err := c.staged()
	want := "words: a word of the local list is in these added lines:\n    f.txt:2\n    f.txt:4\n"
	if err != nil || n != 2 || out.String() != want {
		t.Errorf("got %d hits, %v and %q; want 2 and %q", n, err, out, want)
	}
}

func TestStagedNamesAFileNameWhole(t *testing.T) {
	t.Parallel()
	r := newRepo(t)
	r.write("x-acmeword.txt", "clean\n")
	r.write("ok.txt", "clean\n")
	c, out := r.checker()
	n, err := c.staged()
	want := "words: a word of the local list is in these file names:\n    x-acmeword.txt\n"
	if err != nil || n != 1 || out.String() != want {
		t.Errorf("got %d hits, %v and %q; want 1 and %q", n, err, out, want)
	}
}

// A deleted file and a removed line leave the tree, so they pass, as does a binary file whose
// bytes hold no word.
func TestStagedPassesWhatTheCommitRemoves(t *testing.T) {
	t.Parallel()
	r := newRepo(t)
	r.commit("acmeword.txt", "acmeword\n", "base")
	r.commit("f.txt", "acmeword\nclean\n", "base")
	r.git("rm", "-q", "acmeword.txt")
	r.write("f.txt", "clean\n")
	r.write("b.bin", "\x00\x01clean\x00")
	c, out := r.checker()
	if n, err := c.staged(); err != nil || n != 0 || out.Len() != 0 {
		t.Errorf("got %d hits, %v and %q; want none", n, err, out)
	}
}

// The staged bytes are read as text, a binary file's and one marked -diff included.
func TestStagedReadsABinaryFileAsText(t *testing.T) {
	t.Parallel()
	r := newRepo(t)
	r.write(".gitattributes", "*.bin -diff\n")
	r.write("b.bin", "\x00\x01 acmeword \x00\n")
	c, out := r.checker()
	if n, err := c.staged(); err != nil || n != 1 {
		t.Errorf("got %d hits, %v and %q; want 1", n, err, out)
	}
}

func TestMessage(t *testing.T) {
	t.Parallel()
	text := "a subject\n\n# acmeword in a comment\nbaz_qux in the body\n" +
		"# ------------------------ >8 ------------------------\n+acmeword in the diff\n"
	file := filepath.Join(t.TempDir(), "COMMIT_EDITMSG")
	if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name  string
		given bool
		want  string
	}{
		{"written in the editor", false, "    line 4\n"},
		{"given with -m", true, "    line 3\n    line 4\n    line 6\n"},
	} {
		var out bytes.Buffer
		k := checker{words: standInWords(t), out: &out}
		want := "words: a word of the local list is in these lines of the message:\n" + c.want
		if _, err := k.message(file, c.given); err != nil || out.String() != want {
			t.Errorf("%s: got %v and %q, want %q", c.name, err, out.String(), want)
		}
		noStandIn(t, c.name, out.String())
	}
}
