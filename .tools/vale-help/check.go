package main

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
)

// valeCommand runs the pinned Vale, which .tools/run fetches on its first run. A test swaps it.
var valeCommand = []string{".tools/run", "vale"}

// An alert is the part of Vale's JSON alert that names its place in a text.
type alert struct {
	Check, Message string
	Line           int
	Span           [2]int
}

// A finding is an alert at its text's command, field, line and column.
type finding struct {
	command, field, check, message string
	line, col                      int
}

// check returns the alerts of Vale, with .tools/lint/vale.ini, on the texts. It writes each text
// to a Markdown file of its own, so that an alert's line is the line in its text.
func check(ts []text, stderr io.Writer) ([]finding, error) {
	if len(ts) == 0 {
		return nil, errors.New("no command has help")
	}
	dir, err := os.MkdirTemp("", "vale-help")
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	byPath := map[string]text{}
	for i, t := range ts {
		path := filepath.Join(dir, strconv.Itoa(i)+".md")
		if err := os.WriteFile(path, []byte(t.body+"\n"), 0o600); err != nil {
			return nil, err
		}
		byPath[path] = t
	}
	args := slices.Concat(valeCommand[1:], []string{"--config=.tools/lint/vale.ini", "--output=JSON"}, slices.Sorted(maps.Keys(byPath)))
	cmd := exec.Command(valeCommand[0], args...) //nolint:gosec // the command is the pinned Vale's
	cmd.Stderr = stderr
	out, err := cmd.Output()
	// Vale exits with 1 where it finds an alert of the level error.
	if exit := (*exec.ExitError)(nil); err != nil && (!errors.As(err, &exit) || exit.ExitCode() != 1) {
		return nil, fmt.Errorf("vale: %w", err)
	}
	return findings(out, byPath)
}

// findings maps each alert of Vale's JSON output to its text, in the order of command, field,
// line and column. byPath holds each text by the path of its file.
func findings(out []byte, byPath map[string]text) ([]finding, error) {
	alerts := map[string][]alert{}
	if err := json.Unmarshal(out, &alerts); err != nil {
		return nil, fmt.Errorf("vale's output: %w", err)
	}
	var found []finding
	for path, list := range alerts {
		t, ok := byPath[path]
		if !ok {
			return nil, fmt.Errorf("vale names %s, which holds no text", path)
		}
		for _, a := range list {
			found = append(found, finding{t.command, t.field, a.Check, a.Message, a.Line, a.Span[0]})
		}
	}
	slices.SortFunc(found, func(a, b finding) int {
		return cmp.Or(cmp.Compare(a.command, b.command), cmp.Compare(a.field, b.field),
			cmp.Compare(a.line, b.line), cmp.Compare(a.col, b.col), cmp.Compare(a.check, b.check))
	})
	return found, nil
}
