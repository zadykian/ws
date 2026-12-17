package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// standIn is the list of the tests: stand-in words, never the local list's.
const standIn = "acmeword\n  foo_bar \n# zedword\n\n_\nbaz qux\nÉtoile\n"

func standInWords(t *testing.T) [][]byte {
	t.Helper()
	path := filepath.Join(t.TempDir(), "list")
	if err := os.WriteFile(path, []byte(standIn), 0o600); err != nil {
		t.Fatal(err)
	}
	words, err := readList(path)
	if err != nil {
		t.Fatal(err)
	}
	return words
}

func TestReadListSkipsCommentsAndBlanksAndTrims(t *testing.T) {
	t.Parallel()
	var got []string
	for _, w := range standInWords(t) {
		got = append(got, string(w))
	}
	want := []string{"acmeword", "foo bar", "baz qux", "étoile"}
	if !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestLinesMatchesWholeWordsAlone(t *testing.T) {
	t.Parallel()
	words := standInWords(t)
	for _, c := range []struct {
		name, text string
		want       []int
	}{
		{"a word, in another case", "one\nAcmeWord here\n", []int{2}},
		{"a phrase, a _ for its space", "Foo_Bar", []int{1}},
		{"a phrase across a _ and a space", "x baz_qux y", []int{1}},
		{"a - beside a word", "x-acmeword-y", []int{1}},
		{"a _ beside a word", "x_acmeword_y", []int{1}},
		{"a word inside a longer word", "acmewords and xacmeword and acmeword2", nil},
		{"a later match where the first is inside a word", "acmewords acmeword", []int{1}},
		{"a phrase with two spaces", "foo  bar", nil},
		{"a word beside a letter not in ASCII", "éacmeword", nil},
		{"a word not in ASCII, in another case", "l'ÉTOILE", []int{1}},
		{"a word beside a byte that is not UTF-8", "\xffacmeword\xfe", []int{1}},
		{"a word at the end of a line with no newline", "a\nb acmeword", []int{2}},
		{"a word beside a carriage return", "acmeword\r\nfine\r\n", []int{1}},
		{"a commented word of the list", "zedword", nil},
		{"a clean text", "clean\n", nil},
	} {
		if got := lines(words, []byte(c.text)); !slices.Equal(got, c.want) {
			t.Errorf("%s: got lines %v, want %v", c.name, got, c.want)
		}
	}
}

func TestLinesOfNoWordsHoldNone(t *testing.T) {
	t.Parallel()
	if got := lines(nil, []byte("acmeword")); got != nil {
		t.Errorf("got %v, want no line", got)
	}
}
