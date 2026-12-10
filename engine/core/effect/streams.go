package effect

import (
	"context"
	"io"
)

// Streams runs a command whose bytes pass as they come, both ways. It stands beside Machine, as
// Lines does.
type Streams interface {
	// Stream runs the command with spec's streams and returns its exit code, 128 and the signal's
	// number where a signal ended it. err is a command that did not start, or ctx's end, which
	// stops it. Stdin may be read once more after Stream returns: its caller ends that read.
	Stream(ctx context.Context, spec StreamSpec, name string, args ...string) (exit int, err error)
}

// StreamSpec is what a streamed command reads and writes. A nil Stdin reads as empty, and a nil
// Stdout or Stderr drops what comes. The command takes ws's environment less TERM, which names
// ws's own terminal, with Env's KEY=VALUE entries set.
type StreamSpec struct {
	Stdin          io.Reader
	Stdout, Stderr io.Writer
	Env            []string
	// TTY, where set, gives the command one pseudo-terminal for its three streams, whose bytes go
	// to Stdout. Stderr then takes none.
	TTY *TTY
}

// TTY is a pseudo-terminal's size, and the sizes it takes later, rows and columns, each of which
// the command gets as a SIGWINCH.
type TTY struct {
	Rows, Cols uint16
	Resize     <-chan [2]uint16
}
