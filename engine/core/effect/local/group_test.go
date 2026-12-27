package local_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/zadykian/ws/engine/core/effect/local"
)

func TestRunGroupReturnsTheOutputAndTheExit(t *testing.T) {
	t.Parallel()
	out, err := local.OSMachine{}.RunGroup(t.Context(), "sh", "-c", "echo out; echo why >&2; exit 3")
	if string(out) != "out\n" || err == nil || !strings.Contains(err.Error(), "exit status 3: why") {
		t.Errorf("RunGroup = %q, %v; want out, and exit status 3 with its stderr", out, err)
	}
}

// The command's child outlives it and holds its output, as the ssh of a jump does. The context's
// end stops both, and the call returns before the time that a held output is given.
func TestRunGroupEndsTheCommandsChildWithItsContext(t *testing.T) {
	t.Parallel()
	file := filepath.Join(t.TempDir(), "child")
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		_, err := local.OSMachine{}.RunGroup(ctx, "sh", "-c", `sleep 60 & echo $! >"$1.new" && mv "$1.new" "$1"; wait`, "sh", file)
		done <- err
	}()
	child := 0
	for child == 0 {
		text, err := os.ReadFile(file) //nolint:gosec // the test's own file
		switch {
		case err == nil:
			if child, err = strconv.Atoi(strings.TrimSpace(string(text))); err != nil {
				t.Fatal(err)
			}
		case !errors.Is(err, os.ErrNotExist) || t.Context().Err() != nil:
			t.Fatal(err)
		default:
			time.Sleep(5 * time.Millisecond)
		}
	}
	cancel()
	start := time.Now()
	if err := <-done; err == nil {
		t.Error("a command that its context ended passed")
	}
	if took := time.Since(start); took > 2*time.Second {
		t.Errorf("the call returned %s after its context's end: the child held the output", took)
	}
	// The child is nobody's once sh ends, so init reaps it a moment later.
	for start := time.Now(); syscall.Kill(child, 0) == nil; time.Sleep(5 * time.Millisecond) {
		if time.Since(start) > 10*time.Second {
			t.Fatalf("the child %d still runs", child)
		}
	}
}
