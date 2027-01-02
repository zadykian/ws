package cli

import (
	"errors"
	"io"
	"math"
	"os"

	"golang.org/x/term"
)

// Console is the process's terminal, where its standard input is one, so that a command run
// elsewhere, as in a fork, takes its keys raw and its size.
type Console interface {
	IsTerminal() bool
	// Shows reports whether w is a file on a terminal, as a redirected output is not.
	Shows(w io.Writer) bool
	// Raw sets the terminal raw, and restore gives back its modes.
	Raw() (restore func() error, err error)
	Size() (rows, cols uint16, err error)
	// Resizes says each change of the terminal's size, until stop.
	Resizes() (changes <-chan struct{}, stop func())
	// ReadPassword reads a line with no echo, from a terminal alone: a password never comes from a
	// pipe or a file.
	ReadPassword() ([]byte, error)
}

type stdinConsole struct{ fd int }

func (c stdinConsole) IsTerminal() bool { return term.IsTerminal(c.fd) }

func (stdinConsole) Shows(w io.Writer) bool {
	f, ok := w.(*os.File)
	return ok && term.IsTerminal(int(f.Fd()))
}

func (c stdinConsole) Raw() (func() error, error) {
	old, err := term.MakeRaw(c.fd)
	if err != nil {
		return nil, err
	}
	return func() error { return term.Restore(c.fd, old) }, nil
}

func (c stdinConsole) ReadPassword() ([]byte, error) {
	if !c.IsTerminal() {
		return nil, errors.New("stdin is no terminal, and a password is read from one alone")
	}
	return term.ReadPassword(c.fd)
}

func (c stdinConsole) Size() (rows, cols uint16, err error) {
	w, h, err := term.GetSize(c.fd)
	return clampSize(h), clampSize(w), err
}

// clampSize keeps a terminal's side within what a size frame holds.
func clampSize(n int) uint16 { return uint16(max(0, min(n, math.MaxUint16))) }
