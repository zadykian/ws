package local_test

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/local"
)

// A command that ws passes through reads what is typed at ws, as sudo's question needs.
func TestOSMachinePassGivesTheCommandWsStdin(t *testing.T) { //nolint:paralleltest // it sets os.Stdin, which other tests read
	path := filepath.Join(t.TempDir(), "stdin")
	if err := os.WriteFile(path, []byte("typed\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(path) //nolint:gosec // the test's own temporary file
	if err != nil {
		t.Fatal(err)
	}
	old := os.Stdin
	os.Stdin = f
	t.Cleanup(func() {
		os.Stdin = old
		_ = f.Close()
	})
	var out bytes.Buffer
	if err := (local.OSMachine{Stderr: &out}).Pass(t.Context(), false, "cat"); err != nil || out.String() != "typed\n" {
		t.Errorf("Pass of cat = %q, %v; want ws's own input, typed", out.String(), err)
	}
}

// The input goes to the command that sudo runs, as a password that ikeward reads on stdin.
func TestOSMachineRunRootInputGivesTheCommandItsInput(t *testing.T) {
	t.Parallel()
	m := local.OSMachine{Sudo: []string{"env", "WS_TEST=1"}}
	out, err := m.RunRootInput(t.Context(), []byte("pw\n"), "sh", "-c", `read -r p; echo "$WS_TEST $p"`)
	if err != nil || string(out) != "1 pw\n" {
		t.Errorf("RunRootInput = %q, %v; want 1 pw, as root with the input", out, err)
	}
}
