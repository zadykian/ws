//go:build linux

package cli

import (
	"bytes"
	"os"
	"strings"
	"syscall"
	"testing"

	"golang.org/x/sys/unix"
)

// Raw takes the terminal's echo and line mode, and its restore gives them back.
func TestConsoleRawRestores(t *testing.T) {
	t.Parallel()
	pty, err := os.OpenFile("/dev/ptmx", os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		t.Skipf("no pseudo-terminal here: %v", err)
	}
	defer func() { _ = pty.Close() }()
	c := stdinConsole{fd: int(pty.Fd())}
	if !c.IsTerminal() {
		t.Fatal("a pseudo-terminal is no console")
	}
	before, err := unix.IoctlGetTermios(c.fd, unix.TCGETS)
	if err != nil {
		t.Fatal(err)
	}
	if err := unix.IoctlSetWinsize(c.fd, unix.TIOCSWINSZ, &unix.Winsize{Row: 40, Col: 100}); err != nil {
		t.Fatal(err)
	}
	if rows, cols, err := c.Size(); err != nil || rows != 40 || cols != 100 {
		t.Errorf("size %d %d, %v", rows, cols, err)
	}
	restore, err := c.Raw()
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := unix.IoctlGetTermios(c.fd, unix.TCGETS)
	if raw.Lflag&(unix.ECHO|unix.ICANON) != 0 {
		t.Errorf("raw mode keeps echo or line mode: %#x", raw.Lflag)
	}
	if err := restore(); err != nil {
		t.Fatal(err)
	}
	after, _ := unix.IoctlGetTermios(c.fd, unix.TCGETS)
	if after.Lflag != before.Lflag || after.Iflag != before.Iflag || after.Oflag != before.Oflag {
		t.Errorf("restored %+v, want %+v", after, before)
	}
}

func TestConsoleShowsAFileOnATerminal(t *testing.T) {
	t.Parallel()
	pty, err := os.OpenFile("/dev/ptmx", os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		t.Skipf("no pseudo-terminal here: %v", err)
	}
	defer func() { _ = pty.Close() }()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Close(); _ = w.Close() }()
	c := stdinConsole{}
	if !c.Shows(pty) || c.Shows(w) || c.Shows(&bytes.Buffer{}) {
		t.Errorf("pty %v, pipe %v, buffer %v", c.Shows(pty), c.Shows(w), c.Shows(&bytes.Buffer{}))
	}
}

func TestClampSize(t *testing.T) {
	t.Parallel()
	for n, want := range map[int]uint16{-1: 0, 24: 24, 70000: 65535} {
		if got := clampSize(n); got != want {
			t.Errorf("clampSize(%d) = %d", n, got)
		}
	}
}

func TestStdinConsoleRefusesAPasswordFromAPipe(t *testing.T) {
	t.Parallel()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Close(); _ = w.Close() }()
	if _, err := w.WriteString("made-up\n"); err != nil {
		t.Fatal(err)
	}
	pw, err := stdinConsole{fd: int(r.Fd())}.ReadPassword()
	if err == nil || pw != nil || !strings.Contains(err.Error(), "stdin is no terminal") {
		t.Errorf("ReadPassword from a pipe = %q, %v; want the refusal", pw, err)
	}
}
