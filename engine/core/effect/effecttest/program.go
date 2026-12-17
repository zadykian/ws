package effecttest

import (
	"os"
	"syscall"
	"testing"
)

// WriteProgram writes text at path as a program that the test runs, and holds off each start of a
// process meanwhile. A child that a parallel test starts would inherit the open file, and the
// kernel runs no file that is open to write.
func WriteProgram(t testing.TB, path, text string) {
	t.Helper()
	syscall.ForkLock.RLock()
	defer syscall.ForkLock.RUnlock()
	if err := os.WriteFile(path, []byte(text), 0o700); err != nil { //nolint:gosec // G306: the file runs as a program
		t.Fatal(err)
	}
}
