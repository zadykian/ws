package e2e

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRunKeepsTheStreamsAndTheCode(t *testing.T) {
	t.Parallel()
	r := Run(t.Context(), "sh", "-c", "echo o; echo e >&2; exit 3")
	if r.Stdout != "o\n" || r.Stderr != "e\n" || r.Code != 3 {
		t.Errorf("got stdout %q, stderr %q, code %d; want o, e and 3", r.Stdout, r.Stderr, r.Code)
	}
	if err := r.Exits(3); err != nil {
		t.Errorf("Exits(3): %v", err)
	}
	if r.Bound != Bound {
		t.Errorf("got bound %s, want the default %s", r.Bound, Bound)
	}
}

func TestRunPassesItsArgumentsWhole(t *testing.T) {
	t.Parallel()
	if err := Run(t.Context(), "test", "a b", "=", "a b").Exits(0); err != nil {
		t.Error(err)
	}
}

func TestRunReadsStdin(t *testing.T) {
	t.Parallel()
	r := Cmd{Args: []string{"cat"}, Stdin: strings.NewReader("in\n")}.Run(t.Context())
	if err := Equal(r.Stdout, "in\n"); err != nil {
		t.Error(err)
	}
	if err := Equal(Run(t.Context(), "cat").Stdout, ""); err != nil {
		t.Errorf("no Stdin: %v", err)
	}
}

func TestRunRunsInItsDir(t *testing.T) {
	t.Parallel()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := Equal(Cmd{Args: []string{"pwd", "-P"}, Dir: dir}.Run(t.Context()).Text(), dir); err != nil {
		t.Error(err)
	}
}

// release is a Show that writes the file mark once it has seen want. A command that waits for the
// file then ends only where its output showed while it ran.
type release struct {
	bytes.Buffer

	want, mark string
}

func (r *release) Write(p []byte) (int, error) {
	n, err := r.Buffer.Write(p)
	if strings.HasPrefix(r.String(), r.want) {
		if err := os.WriteFile(r.mark, nil, 0o600); err != nil {
			return n, err
		}
	}
	return n, err
}

func TestShowJoinsTheStreamsAsTheyRun(t *testing.T) {
	t.Parallel()
	mark := filepath.Join(t.TempDir(), "shown")
	shown := &release{want: "a\nb\n", mark: mark}
	r := Cmd{
		Args:  []string{"sh", "-c", `echo a; echo b >&2; until [ -e "$1" ]; do sleep 0.05; done; echo c`, "sh", mark},
		Bound: 5 * time.Second, Show: shown,
	}.Run(t.Context())
	if err := r.Exits(0); err != nil {
		t.Fatalf("a and b did not show while the command ran: %v", err)
	}
	if shown.String() != "a\nb\nc\n" || r.Stdout != "a\nb\nc\n" || r.Stderr != "" {
		t.Errorf("got shown %q, stdout %q, stderr %q; want a, b and c in both, in order, and no stderr",
			shown.String(), r.Stdout, r.Stderr)
	}
}

func TestACommandPastItsBoundStops(t *testing.T) {
	t.Parallel()
	start := time.Now()
	r := Cmd{Args: []string{"sleep", "30"}, Bound: 200 * time.Millisecond}.Run(t.Context())
	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("it took %s", took)
	}
	err := r.Exits(0)
	if !errors.Is(err, ErrBound) {
		t.Fatalf("got %v, want ErrBound", err)
	}
	if want := "sleep 30 hit its bound of 200ms, want exit 0"; err.Error() != want {
		t.Errorf("got %q, want %q", err, want)
	}
}

// A child that holds the output pipe keeps Run waiting until it ends. A quick return shows that the
// bound's signal reached the child too, as timeout's reaches its whole group.
func TestTheBoundStopsTheCommandsChildren(t *testing.T) {
	t.Parallel()
	start := time.Now()
	r := Cmd{Args: []string{"sh", "-c", "sleep 30 & wait"}, Bound: 200 * time.Millisecond}.Run(t.Context())
	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("it took %s", took)
	}
	if err := r.Exits(0); !errors.Is(err, ErrBound) {
		t.Errorf("got %v, want ErrBound", err)
	}
}

func TestACommandThatDoesNotStartFails(t *testing.T) {
	t.Parallel()
	r := Run(t.Context(), "/nonexistent/program")
	err := r.Exits(0)
	if err == nil || errors.Is(err, ErrBound) || r.Code != -1 {
		t.Errorf("got %v and code %d, want an error of no bound and -1", err, r.Code)
	}
	if err := Run(t.Context()).Exits(0); err == nil {
		t.Error("a command of no program passed")
	}
}

// trapped is a command that catches the signal of its bound, as ws's own long commands do.
var trapped = []string{"sh", "-c", `trap "exit 3" TERM; sleep 30 & wait`}

func TestHowACommandEnded(t *testing.T) {
	t.Parallel()
	const cut = 500 * time.Millisecond
	for _, c := range []struct {
		name    string
		args    []string
		bound   time.Duration
		code    int
		refused bool
		ended   bool
		// how is what an error says of the command's end.
		how string
	}{
		{"it dies of SIGTERM at its bound", []string{"sleep", "30"}, cut, -1, false, false, " hit its bound of 500ms, "},
		{"it traps SIGTERM at its bound and exits 3", trapped, cut, -1, false, false, " hit its bound of 500ms, "},
		{"it exits 2 by itself", []string{"sh", "-c", "exit 2"}, 0, 2, true, true, " exited 2, "},
		{"it exits 0 by itself", []string{"true"}, 0, 0, false, true, " exited 0, "},
		{"it kills itself by SIGSEGV", []string{"sh", "-c", "ulimit -c 0; kill -SEGV $$"}, 0, -1, false, false,
			" died of a signal: segmentation fault"},
		{"it never starts", []string{"/nonexistent/program"}, 0, -1, false, false, "no such file or directory, "},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			r := Cmd{Args: c.args, Bound: c.bound}.Run(t.Context())
			if r.Code != c.code {
				t.Errorf("got code %d, want %d", r.Code, c.code)
			}
			// holds checks an answer: nil where ok, and else an error that says how the command ended
			// and what was wanted, and wraps ErrBound for a cut alone.
			holds := func(answer string, err error, ok bool, want string) {
				t.Helper()
				if ok {
					if err != nil {
						t.Errorf("%s: got %v, want nil", answer, err)
					}
					return
				}
				if err == nil || !strings.Contains(err.Error(), c.how) || !strings.Contains(err.Error(), want) {
					t.Errorf("%s: got %v, want an error that holds %q and %q", answer, err, c.how, want)
				}
				if errors.Is(err, ErrBound) != (c.bound == cut) {
					t.Errorf("%s: got %v, want ErrBound: %t", answer, err, c.bound == cut)
				}
			}
			holds("Exits(9)", r.Exits(9), false, ", want exit 9")
			holds("Refused", r.Refused(), c.refused, ", want a refusal")
			holds("Ended", r.Ended(), c.ended, ", want it to exit by itself")
		})
	}
}

// onWrite is a Show that calls itself on each write.
type onWrite func()

func (f onWrite) Write(p []byte) (int, error) {
	f()
	return len(p), nil
}

func TestACommandCutAsItsTestEndsHasNoCode(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	// The test ends once the child runs, which its line shows: the child is past the trap it inherits,
	// so the stop ends it too.
	script := `trap "exit 3" TERM; sh -c "echo up; exec sleep 30" & wait`
	r := Cmd{Args: []string{"sh", "-c", script}, Show: onWrite(cancel)}.Run(ctx)
	if r.Code != -1 {
		t.Errorf("got code %d, want -1", r.Code)
	}
	if err := r.Exits(3); err == nil || !strings.Contains(err.Error(), "was stopped as its test ended") {
		t.Errorf("Exits(3): got %v, want an error of the test's end", err)
	}
}

// A busy machine can pass a short bound, or a test's end, before the command starts. The error is the
// cut's all the same, as Check stops its test on ErrBound alone.
func TestACommandCutBeforeItStarts(t *testing.T) {
	t.Parallel()
	err := Cmd{Args: []string{"sleep", "30"}, Bound: time.Nanosecond}.Run(t.Context()).Exits(0)
	if want := "sleep 30 hit its bound of 1ns, want exit 0"; !errors.Is(err, ErrBound) || err.Error() != want {
		t.Errorf("past its bound: got %v, want ErrBound and %q", err, want)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	err = Run(ctx, "sleep", "30").Exits(0)
	if want := "sleep 30 was stopped as its test ended: context canceled, want exit 0"; err == nil || err.Error() != want {
		t.Errorf("past its test: got %v, want %q", err, want)
	}
	err = Run(ctx, "ws-no-such-program").Exits(0)
	if err == nil || !strings.Contains(err.Error(), "executable file not found") {
		t.Errorf("no program, past its test: got %v, want the program named as missing", err)
	}
}

func TestAFailureNamesTheCommandAndTheTails(t *testing.T) {
	t.Parallel()
	err := Run(t.Context(), "sh", "-c", "seq 30; echo e >&2; exit 4").Exits(0)
	want := "sh -c \"seq 30; echo e >&2; exit 4\" exited 4, want exit 0\nstdout, its last 20 lines:\n  " +
		strings.Join(strings.Fields("11 12 13 14 15 16 17 18 19 20 21 22 23 24 25 26 27 28 29 30"), "\n  ") +
		"\nstderr:\n  e"
	if err == nil || err.Error() != want {
		t.Errorf("got:\n%v\nwant:\n%s", err, want)
	}
}

func TestEmpty(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name string
		args []string
		ok   bool
	}{
		{"an empty passes where its command passes and prints nothing", []string{"true"}, true},
		{"an empty fails where its command fails", []string{"false"}, false},
		{"an empty fails where its command prints", []string{"echo", "a"}, false},
		{"an empty passes where its command prints newlines alone", []string{"printf", "\\n\\n"}, true},
		{"an empty fails where its command prints a line after a newline", []string{"printf", "\\na"}, false},
		{"an empty fails where its command prints a blank", []string{"printf", " \\n"}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if err := Run(t.Context(), c.args...).Empty(); (err == nil) != c.ok {
				t.Errorf("got %v, want it to pass: %t", err, c.ok)
			}
		})
	}
}

func TestText(t *testing.T) {
	t.Parallel()
	if err := Equal(Run(t.Context(), "printf", "a\nb\n\n").Text(), "a\nb"); err != nil {
		t.Error(err)
	}
}

func TestEqual(t *testing.T) {
	t.Parallel()
	if err := Equal(2, 2); err != nil {
		t.Error(err)
	}
	if err := Equal("a", "b"); err == nil || err.Error() != `got "a", want "b"` {
		t.Errorf("got %v", err)
	}
}
