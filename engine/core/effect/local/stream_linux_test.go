//go:build linux

package local_test

import (
	"bytes"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/effect/local"
)

func TestStreamWithATTYGivesOnePty(t *testing.T) {
	t.Parallel()
	tty := &effect.TTY{Rows: 24, Cols: 80}
	exit, out, errs, err := stream(t.Context(), effect.StreamSpec{TTY: tty}, "tty; test -t 0 && test -t 1 && test -t 2 && echo all; stty size; echo e >&2")
	if err != nil || exit != 0 || errs != "" {
		t.Fatalf("exit %d, stderr %q, %v", exit, errs, err)
	}
	for _, want := range []string{"/dev/pts/", "all\r\n", "24 80\r\n", "e\r\n"} {
		if !strings.Contains(out, want) {
			t.Errorf("out %q holds no %q", out, want)
		}
	}
}

// A size sent after the start reaches the command's terminal.
func TestStreamResizeSetsTheSize(t *testing.T) {
	t.Parallel()
	resize := make(chan [2]uint16)
	stdin, in := io.Pipe()
	defer func() { _ = in.Close() }()
	var out bytes.Buffer
	done := make(chan error, 1)
	spec := effect.StreamSpec{Stdin: stdin, Stdout: &out, TTY: &effect.TTY{Rows: 24, Cols: 80, Resize: resize}}
	go func() {
		// The script waits for a line, so that the size is set before it reads it.
		_, err := local.OSMachine{}.Stream(t.Context(), spec, "sh", "-c", "read -r _; stty size")
		done <- err
	}()
	// The second send waits for the first's set, as the stream takes a size only between two sets.
	resize <- [2]uint16{50, 132}
	resize <- [2]uint16{50, 132}
	if _, err := in.Write([]byte("go\n")); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err != nil || !strings.Contains(out.String(), "50 132") {
			t.Errorf("out %q, %v, want the new size", out.String(), err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the stream did not end")
	}
}

// The exit code of a command on a terminal is its own.
func TestStreamWithATTYReturnsTheExitCode(t *testing.T) {
	t.Parallel()
	if exit, _, _, err := stream(t.Context(), effect.StreamSpec{TTY: &effect.TTY{Rows: 1, Cols: 1}}, "exit 7"); err != nil || exit != 7 {
		t.Errorf("exit %d, %v, want 7", exit, err)
	}
}
