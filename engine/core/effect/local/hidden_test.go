package local

import (
	"bytes"
	"context"
	"slices"
	"strings"
	"testing"
)

// The variables of the tests: two made-up inputs that the machine hides, and git's GIT_DIR.
const (
	hiddenA = "WS_TEST_HIDDEN_A"
	hiddenB = "WS_TEST_HIDDEN_B"
)

// childNames runs /usr/bin/env by each way of the machine's that starts a command. It returns the
// names of the variables that each child saw, by the way's name, and fails where a child's output
// holds one of the absent values. No value leaves the function.
func childNames(t *testing.T, m OSMachine, absent ...string) map[string][]string {
	ctx := context.Background()
	var shown bytes.Buffer
	m.Stderr, m.Sudo = &shown, []string{}
	ways := map[string]func() ([]byte, error){
		"Run":      func() ([]byte, error) { return m.Run(ctx, "/usr/bin/env") },
		"RunInput": func() ([]byte, error) { return m.RunInput(ctx, nil, "/usr/bin/env") },
		"RunRoot":  func() ([]byte, error) { return m.RunRoot(ctx, "/usr/bin/env") },
		"RunShown": func() ([]byte, error) { return m.RunShown(ctx, true, "/usr/bin/env") },
		"PassInput": func() ([]byte, error) {
			shown.Reset()
			err := m.PassInput(ctx, nil, "/usr/bin/env")
			return shown.Bytes(), err
		},
		"Pass": func() ([]byte, error) {
			shown.Reset()
			err := m.Pass(ctx, false, "/usr/bin/env")
			return shown.Bytes(), err
		},
		"PassLines": func() ([]byte, error) {
			var taken []byte
			err := m.PassLines(ctx, nil, func(line string) bool { taken = append(taken, line+"\n"...); return true }, "/usr/bin/env")
			return taken, err
		},
	}
	got := map[string][]string{}
	for way, run := range ways {
		out, err := run()
		if err != nil {
			t.Fatalf("%s of /usr/bin/env: %v", way, err)
		}
		for _, value := range absent {
			if strings.Contains(string(out), value) {
				t.Errorf("%s: the child's output holds a value that the machine hides", way)
			}
		}
		for line := range strings.Lines(string(out)) {
			name, _, _ := strings.Cut(line, "=")
			got[way] = append(got[way], name)
		}
	}
	return got
}

// TestNoChildSeesAHiddenName pins the machine's drop: every way of starting a command leaves out
// the names it hides, and git's variables, as before.
func TestNoChildSeesAHiddenName(t *testing.T) {
	t.Setenv(hiddenA, "made-up-a")
	t.Setenv(hiddenB, "made-up-b")
	t.Setenv("GIT_DIR", "/nowhere")
	t.Setenv("WS_TEST_SHOWN", "made-up")
	for way, names := range childNames(t, OSMachine{Hidden: []string{hiddenA, hiddenB}}, "made-up-a", "made-up-b") {
		for _, name := range []string{hiddenA, hiddenB, "GIT_DIR"} {
			if slices.Contains(names, name) {
				t.Errorf("%s: the child saw %s, which the machine drops", way, name)
			}
		}
		if !slices.Contains(names, "WS_TEST_SHOWN") {
			t.Errorf("%s: the child lacks WS_TEST_SHOWN, which the machine does not hide", way)
		}
	}
}

// TestHandKeepsTheNamedAlone pins the hand-over: a handed machine's child sees the names it hands,
// and still none of the others it hides, nor git's.
func TestHandKeepsTheNamedAlone(t *testing.T) {
	t.Setenv(hiddenA, "made-up-a")
	t.Setenv(hiddenB, "made-up-b")
	t.Setenv("GIT_DIR", "/nowhere")
	m, ok := OSMachine{Hidden: []string{hiddenA, hiddenB}}.Hand([]string{hiddenA}).(OSMachine)
	if !ok {
		t.Fatal("Hand returned no OSMachine")
	}
	for way, names := range childNames(t, m, "made-up-b") {
		if !slices.Contains(names, hiddenA) || slices.Contains(names, hiddenB) || slices.Contains(names, "GIT_DIR") {
			t.Errorf("%s: the child saw %s %t, %s %t and GIT_DIR %t; want the handed name alone", way,
				hiddenA, slices.Contains(names, hiddenA), hiddenB, slices.Contains(names, hiddenB), slices.Contains(names, "GIT_DIR"))
		}
	}
}

// TestExecDropsAHiddenName pins Exec's env: the program that replaces ws gets no hidden name but
// one that env sets.
func TestExecDropsAHiddenName(t *testing.T) {
	t.Setenv(hiddenA, "made-up-a")
	t.Setenv(hiddenB, "made-up-b")
	env := OSMachine{Hidden: []string{hiddenA, hiddenB}}.execEnv([]string{hiddenB + "=set"})
	names := []string{}
	for _, e := range env {
		name, _, _ := strings.Cut(e, "=")
		names = append(names, name)
	}
	if slices.Contains(names, hiddenA) || !slices.Contains(env, hiddenB+"=set") {
		t.Errorf("Exec's env holds %s %t and %s=set %t; want the set entry alone", hiddenA,
			slices.Contains(names, hiddenA), hiddenB, slices.Contains(env, hiddenB+"=set"))
	}
}
