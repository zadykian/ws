package main

import (
	"bytes"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

// fakeVale alerts on line 2 of the last file it gets, and exits with 1, as Vale does then.
const fakeVale = `eval "last=\${$#}"
printf '{"%s":[{"Check":"X.Rule","Message":"m.","Line":2,"Span":[3,5]}]}' "$last"
exit 1`

func withVale(t *testing.T, script string) {
	valeCommand = []string{"sh", "-c", script, "vale"}
	t.Cleanup(func() { valeCommand = []string{".tools/run", "vale"} })
}

func TestCheck(t *testing.T) { //nolint:paralleltest // it sets valeCommand, which other tests read
	withVale(t, fakeVale)
	// The files sort as text, so 1.md comes last.
	found, err := check([]text{{"ws", "short help", "set up"}, {"ws a", "long help", "Have b.\nThen c."}}, os.Stderr)
	if want := []finding{{"ws a", "long help", "X.Rule", "m.", 2, 3}}; err != nil || !slices.Equal(found, want) {
		t.Errorf("got %v, %v, want %v", found, err, want)
	}
	if _, err := check(nil, os.Stderr); err == nil {
		t.Error("no text: got no error")
	}
}

func TestFindings(t *testing.T) {
	t.Parallel()
	byPath := map[string]text{"/t/0.md": {"ws", "long help", "x"}}
	found, err := findings([]byte(`{"/t/0.md": [{"Check": "B", "Message": "late.", "Line": 2, "Span": [1, 4]},
		{"Check": "A", "Message": "early.", "Line": 1, "Span": [5, 6]}]}`), byPath)
	want := []finding{{"ws", "long help", "A", "early.", 1, 5}, {"ws", "long help", "B", "late.", 2, 1}}
	if err != nil || !slices.Equal(found, want) {
		t.Errorf("got %v, %v, want %v", found, err, want)
	}
	for _, out := range []string{`{"/t/9.md": [{"Line": 3}]}`, `{"Code": "E100"}`} {
		if _, err := findings([]byte(out), byPath); err == nil {
			t.Errorf("%s maps", out)
		}
	}
}

func TestRun(t *testing.T) { //nolint:paralleltest // it sets valeCommand, which other tests read
	withVale(t, fakeVale)
	var stdout, stderr bytes.Buffer
	if code := run([]*cobra.Command{tree("Have b.\nThen c.")}, &stdout, &stderr); code != 1 || !strings.HasSuffix(stdout.String(), ":2:3 X.Rule m.\n") {
		t.Errorf("got %d and %q, want 1 and an alert", code, &stdout)
	}
	withVale(t, "exit 2")
	if code := run([]*cobra.Command{tree("")}, &stdout, &stderr); code != 2 || !strings.Contains(stderr.String(), "vale-help: vale:") {
		t.Errorf("Vale fails: got %d and %q, want 2", code, &stderr)
	}
	withVale(t, "printf '{}'")
	stdout.Reset()
	if code := run([]*cobra.Command{tree("")}, &stdout, &stderr); code != 0 || stdout.Len() != 0 {
		t.Errorf("no alert: got %d and %q, want 0", code, &stdout)
	}
}
