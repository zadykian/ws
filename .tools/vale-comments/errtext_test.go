package main

import (
	"slices"
	"testing"
)

func TestGoMirrorErrors(t *testing.T) {
	t.Parallel()
	src := "package p\n\n" +
		"var a = errors.New(\"é is \\\"x\\\" here\")\n" +
		"var b = fmt.Errorf(\"  %s lacks it: \"+\n\t\"run ws\", n)\n" +
		"var c = errors.New(\"path \" + p + \" is bad\")\n" +
		"var d = fmt.Errorf(`raw %w`, err)\n" +
		"var e = errors.New(msg)\n" +
		"var f = log.Printf(\"not an error\")\n"
	m, err := goMirror([]byte(src), true)
	if err != nil {
		t.Fatal(err)
	}
	expect(t, m, map[string]origin{
		`é is  "x " here`: {3, 21}, "%s lacks it:": {4, 23}, "run ws": {5, 3},
		"path": {6, 21}, "is bad": {6, 36}, "raw %w": {7, 21},
	})
	// Each error is a paragraph of its own.
	if i := slices.Index(m.lines, "path"); m.lines[i-1] != "" {
		t.Errorf("an error joins the one before: %q", m.lines)
	}
	if m, err := goMirror([]byte(src), false); err != nil || m.texts != 0 {
		t.Errorf("a test's errors: got %v, %v, want none", m, err)
	}
}

func TestSentences(t *testing.T) {
	t.Parallel()
	for text, want := range map[string]int{
		"x is missing":                       1,
		"x is missing: run ws setup":         1,
		"x is missing. Run ws setup":         1,
		"x is missing. y is too":             2,
		"x is missing! y is too? z is":       3,
		"count it: %w. --force stops it":     2,
		"it changed. Pass --force":           1,
		"x is missing. Run ws setup. %w":     1,
		"run a. Run b. Run c":                2,
		"Run ws setup. x is missing":         2,
		"Run ws setup":                       1,
		"the locale %q is none here. %s":     1,
		"%w. %v":                             0,
		"neither age1... nor ssh-ed25519":    1,
		"a dest without *, ? or [":           1,
		"it ends.":                           1,
		"x is missing. Set WS_X to fix that": 1,
	} {
		if got := sentences(text); got != want {
			t.Errorf("%q: got %d sentences, want %d", text, got, want)
		}
	}
}

func TestErrorFinding(t *testing.T) {
	t.Parallel()
	src := "package p\n\nvar a = errors.New(\"one. two\")\nvar b = errors.New(\"one\")\n"
	m, err := goMirror([]byte(src), true)
	if err != nil {
		t.Fatal(err)
	}
	want := []finding{{check: sentencesCheck, line: 3, col: 20,
		message: "An error's text holds 2 sentences, its fix aside: keep it to one."}}
	if !slices.Equal(m.long, want) {
		t.Errorf("got %v, want %v", m.long, want)
	}
	m.file = "a.go"
	found, err := findings([]byte("{}"), map[string]*mirror{"/m/a.go.md": m})
	if want[0].file = "a.go"; err != nil || !slices.Equal(found, want) {
		t.Errorf("findings: got %v, %v, want %v", found, err, want)
	}
}
