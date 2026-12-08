package cli

import (
	"io"
	"math"
	"os"

	"golang.org/x/term"
)

// Console is the process's terminal, where its standard input is one, so that a command run
// elsewhere, as in a fork, takes its keys raw and its size.
type Console interface {
	IsTerminal() bool
	// Raw sets the terminal raw, and restore gives back its modes.
	Raw() (restore func() error, err error)
	Size() (rows, cols uint16, err error)
	// Resizes says each change of the terminal's size, until stop.
	Resizes() (changes <-chan struct{}, stop func())
}

// stdinConsole is the Console of the standard input's file descriptor.
type stdinConsole struct{ fd int }

func (c stdinConsole) IsTerminal() bool { return term.IsTerminal(c.fd) }

func (c stdinConsole) Raw() (func() error, error) {
	old, err := term.MakeRaw(c.fd)
	if err != nil {
		return nil, err
	}
	return func() error { return term.Restore(c.fd, old) }, nil
}

func (c stdinConsole) Size() (rows, cols uint16, err error) {
	w, h, err := term.GetSize(c.fd)
	return clampSize(h), clampSize(w), err
}

// IsTerminal reports whether w is a file on a terminal, as a command's standard output may be.
func IsTerminal(w io.Writer) bool {
	f, ok := w.(*os.File)
	return ok && term.IsTerminal(int(f.Fd()))
}

// clampSize keeps a terminal's side within what a size frame holds.
func clampSize(n int) uint16 { return uint16(max(0, min(n, math.MaxUint16))) }
