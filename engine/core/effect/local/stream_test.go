package local_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/effect/local"
)

var _ effect.Streams = local.OSMachine{}

// stream runs the script under sh with stdin, and returns its exit code and what reached each
// stream.
func stream(ctx context.Context, spec effect.StreamSpec, script string) (int, string, string, error) {
	var out, errs bytes.Buffer
	spec.Stdout, spec.Stderr = &out, &errs
	exit, err := local.OSMachine{}.Stream(ctx, spec, "sh", "-c", script)
	return exit, out.String(), errs.String(), err
}

// onWrite is a Writer that calls itself on each write. A command's first line then shows that it
// runs.
type onWrite func()

func (f onWrite) Write(p []byte) (int, error) {
	f()
	return len(p), nil
}

func TestStreamKeepsStdoutAndStderrApart(t *testing.T) {
	t.Parallel()
	exit, out, errs, err := stream(t.Context(), effect.StreamSpec{}, "echo o; echo e >&2; echo o2")
	if err != nil || exit != 0 || out != "o\no2\n" || errs != "e\n" {
		t.Errorf("exit %d, out %q, err %q, %v", exit, out, errs, err)
	}
}

// Every byte value passes through as it came, both ways.
func TestStreamPassesEveryByte(t *testing.T) {
	t.Parallel()
	var all []byte
	for i := range 4 {
		for b := range 256 {
			all = append(all, byte(b+i))
		}
	}
	_, out, _, err := stream(t.Context(), effect.StreamSpec{Stdin: bytes.NewReader(all)}, "cat")
	if err != nil || out != string(all) {
		t.Errorf("cat gave %d bytes, %v, want the %d sent", len(out), err, len(all))
	}
}

func TestStreamReturnsTheExitCode(t *testing.T) {
	t.Parallel()
	for script, want := range map[string]int{"exit 7": 7, "true": 0, "kill -TERM $$": 143} {
		if exit, _, _, err := stream(t.Context(), effect.StreamSpec{}, script); err != nil || exit != want {
			t.Errorf("%s = %d, %v, want %d", script, exit, err, want)
		}
	}
}

// ws's TERM names its own terminal, so the command takes Env's alone.
func TestStreamSetsTERMFromEnvAlone(t *testing.T) {
	t.Setenv("TERM", "ws-own")
	_, out, _, _ := stream(t.Context(), effect.StreamSpec{}, "printenv TERM || echo unset")
	if out != "unset\n" {
		t.Errorf("TERM = %q, want none of ws's", out)
	}
	_, out, _, _ = stream(t.Context(), effect.StreamSpec{Env: []string{"TERM=xterm"}}, "printenv TERM")
	if out != "xterm\n" {
		t.Errorf("TERM = %q, want Env's", out)
	}
}

// A command that never reads its input still ends, and its end waits on no read of Stdin.
func TestStreamEndsWhileStdinIsOpen(t *testing.T) {
	t.Parallel()
	stdin, open := io.Pipe()
	defer func() { _ = open.Close() }()
	done := make(chan error, 1)
	go func() {
		_, _, _, err := stream(t.Context(), effect.StreamSpec{Stdin: stdin}, "exit 0")
		done <- err
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Error(err)
		}
	case <-time.After(2 * time.Second):
		t.Error("the stream waited on its open input")
	}
}

// A file for stdin reaches the command as itself, with no copy that reads it first. Else ws, in
// the background of a shell, would stop on the terminal's SIGTTIN while the command reads nothing.
func TestStreamGivesAFileStdinAsItIs(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "stdin")
	if err := os.WriteFile(path, []byte("in"), 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(path) //nolint:gosec // the test's own temporary file
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	exit, out, _, err := stream(t.Context(), effect.StreamSpec{Stdin: f}, "test -f /dev/stdin && cat")
	if exit != 0 || out != "in" || err != nil {
		t.Errorf("exit %d, out %q, %v: want the file itself as stdin", exit, out, err)
	}
}

func TestStreamStopsOnCancel(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	spec := effect.StreamSpec{Stdout: onWrite(cancel)}
	exit, err := local.OSMachine{}.Stream(ctx, spec, "sh", "-c", "echo up; exec sleep 30")
	if !errors.Is(err, context.Canceled) || exit != 143 {
		t.Errorf("exit %d, %v, want SIGTERM's code and the context's end", exit, err)
	}
}

// A context that ended before the command starts gives the exit code of no command and its own end.
func TestStreamStartsNothingPastItsContext(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	ran := filepath.Join(t.TempDir(), "ran")
	exit, err := local.OSMachine{}.Stream(ctx, effect.StreamSpec{}, "touch", ran)
	if !errors.Is(err, context.Canceled) || exit != -1 {
		t.Errorf("exit %d, %v, want -1 and the context's end", exit, err)
	}
	if _, err := os.Stat(ran); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the command ran past its context: %v", err)
	}
}

func TestStreamThatDoesNotStartFails(t *testing.T) {
	t.Parallel()
	exit, err := local.OSMachine{}.Stream(t.Context(), effect.StreamSpec{}, "/no/such/command")
	if err == nil || !strings.Contains(err.Error(), "/no/such/command") || exit != -1 {
		t.Errorf("exit %d, %v, want the command's failure", exit, err)
	}
}
