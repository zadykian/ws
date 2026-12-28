package main

import (
	"strings"
	"testing"
)

func TestTail(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, text, want string
		n                int
	}{
		{"no output", "", "", 3},
		{"fewer lines than kept", "a\nb\n", "a\nb\n", 3},
		{"the last lines alone", "a\nb\nc\nd\n", "c\nd\n", 2},
		{"a last line with no newline", "a\nb\nc", "b\nc\n", 2},
	} {
		if got := tail(c.text, c.n); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

func TestAmong(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ name, list, want string }{
		{"both guests", "main\nreview\n", "main review"},
		{"main alone, beside its forks", "main\nmain-1a2b\n", "main"},
		{"a list that failed", "", ""},
	} {
		if got := strings.Join(among(c.list, "main", "review"), " "); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

func TestPrintGroup(t *testing.T) {
	t.Parallel()
	var b strings.Builder
	printGroup(&b, "incus list", "a\nb")
	if want := "::group::incus list\na\nb\n::endgroup::\n"; b.String() != want {
		t.Errorf("got %q, want %q", b.String(), want)
	}
}

func TestRunNamesACommandThatDoesNotStart(t *testing.T) {
	t.Parallel()
	var b strings.Builder
	run(t.Context(), &b, "/nonexistent/command", "arg")
	got := b.String()
	if !strings.HasPrefix(got, "::group::/nonexistent/command arg\n") || !strings.Contains(got, "no such file") ||
		!strings.HasSuffix(got, "::endgroup::\n") {
		t.Errorf("got %q, want the command's group with its error", got)
	}
}
