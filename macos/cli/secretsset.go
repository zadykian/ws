package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os/signal"
	"syscall"

	"github.com/spf13/cobra"
	"golang.org/x/term"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/macos/roles/secrets"
)

const (
	// The modes of a terminal that marks a paste, so that its newlines end no value.
	pasteOn  = "\x1b[?2004h"
	pasteOff = "\x1b[?2004l"
	// The marks around a paste.
	pasteStart = "\x1b[200~"
	pasteEnd   = "\x1b[201~"
)

func newSecretsSetCmd(p enginecli.Env) *cobra.Command {
	return &cobra.Command{
		Use:   "set NAME...",
		Short: "set inputs of the secrets repository by one pull request",
		Long: "It asks for the value of each NAME with no echo, and takes a paste of several lines as one value. " +
			"Without a terminal it takes one NAME and the whole of standard input, as `< key.pem` gives a file. " +
			"A card signs the change's commit, by its PIN and a touch, and the pull request merges once its checks pass.",
		Args: cobra.MinimumNArgs(1),
		RunE: func(c *cobra.Command, names []string) error {
			if p.Euid == 0 {
				return errors.New("run it as yourself, not root")
			}
			// A signal ends the context, not ws, so that set restores the terminal and removes its clone.
			ctx, stop := signal.NotifyContext(c.Context(), syscall.SIGINT, syscall.SIGTERM)
			defer stop()
			in := secretValues{console: p.Console, in: c.InOrStdin(), errOut: c.ErrOrStderr()}
			return secrets.Set{M: p.Machine, Getenv: p.Getenv, Ask: in.ask, Out: c.OutOrStdout()}.Run(ctx, names)
		},
	}
}

// secretValues reads the values of secrets: each at a prompt, or one from a pipe or a file.
type secretValues struct {
	console enginecli.Console
	in      io.Reader
	errOut  io.Writer
}

// ask gives take the value of each name, as secrets.Set asks for them.
func (v secretValues) ask(ctx context.Context, names []string, take func([]byte) error) error {
	if v.console.IsTerminal() {
		return v.prompt(ctx, names, take)
	}
	if len(names) > 1 {
		return errors.New("standard input gives one value: give one NAME, or run it at a terminal")
	}
	value, err := await(ctx, func() ([]byte, error) { return io.ReadAll(v.in) })
	if err != nil {
		return fmt.Errorf("cannot read the value of %s from standard input, so nothing is set: %w", names[0], err)
	}
	return take(value)
}

// prompt asks for each value on the raw terminal, which sends a Ctrl-C as a key. One reader serves
// every prompt, as it may hold what was typed ahead.
func (v secretValues) prompt(ctx context.Context, names []string, take func([]byte) error) error {
	// The paste's mode is set by stderr too: without it, a paste's first line would end the value.
	if !v.console.Shows(v.errOut) {
		return errors.New("stderr is no terminal, so no prompt shows and nothing is set: run it with stderr at the terminal")
	}
	_, _ = fmt.Fprintln(v.errOut, "paste or type each value, which shows nothing, then press Enter")
	restore, err := v.console.Raw()
	if err != nil {
		return fmt.Errorf("cannot set the terminal raw: %w", err)
	}
	_, _ = fmt.Fprint(v.errOut, pasteOn)
	defer func() {
		_, _ = fmt.Fprint(v.errOut, pasteOff)
		_ = restore()
	}()
	// The reader prints a line for each line of a paste, so its output goes nowhere.
	in := &pasteReader{in: v.in}
	t := term.NewTerminal(struct {
		io.Reader
		io.Writer
	}{in, io.Discard}, "")
	for _, name := range names {
		_, _ = fmt.Fprintf(v.errOut, "%s: ", name)
		value, err := await(ctx, func() ([]byte, error) { return readValue(t, in) })
		_, _ = fmt.Fprint(v.errOut, "\r\n")
		if err != nil {
			return fmt.Errorf("no value of %s, so nothing is set: %w", name, err)
		}
		if err := take(value); err != nil {
			return err
		}
	}
	return nil
}

// errKeyedOut is a prompt that a key ended: a raw terminal sends no signal and no end of input.
var errKeyedOut = errors.New("a Ctrl-C or a Ctrl-D ended the prompt")

// pasteReader hands t one byte a read, so that it knows whether the line that t just ended lies in a
// paste. t's own ErrPasteIndicator misses a paste with a key typed before it.
type pasteReader struct {
	in   io.Reader
	last [len(pasteStart)]byte
	open bool
}

func (r *pasteReader) Read(p []byte) (int, error) {
	if len(p) == 0 {
		// t's buffer is full of a key's sequence that never ends, and t would ask for ever.
		return 0, io.ErrShortBuffer
	}
	n, err := r.in.Read(p[:1])
	if n == 0 {
		return 0, err
	}
	// t joins a CRLF only where one read holds both.
	crlf := r.last[len(r.last)-1] == '\r' && p[0] == '\n'
	copy(r.last[:], r.last[1:])
	r.last[len(r.last)-1] = p[0]
	switch string(r.last[:]) {
	case pasteStart:
		r.open = true
	case pasteEnd:
		r.open = false
	}
	if crlf {
		return 0, err
	}
	return n, err
}

// readValue reads a value from t, which reads in, up to the Enter that no paste holds.
func readValue(t *term.Terminal, in *pasteReader) ([]byte, error) {
	var lines [][]byte
	defer func() {
		for _, line := range lines {
			clear(line)
		}
	}()
	for {
		line, err := t.ReadPassword("")
		switch {
		case errors.Is(err, io.EOF):
			return nil, errKeyedOut
		case err != nil && !errors.Is(err, term.ErrPasteIndicator):
			return nil, err
		}
		if lines = append(lines, []byte(line)); !in.open {
			return bytes.Join(lines, []byte("\n")), nil
		}
	}
}
