package e2e

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// Bound is a command's bound where its Cmd gives none. A service that hangs fails its case in a
// minute, long before the step's -test.timeout ends the run.
const Bound = 60 * time.Second

// waitDelay is how long a command's output may stay open past its end or its stop, as a process
// it left in the background can hold it.
const waitDelay = 10 * time.Second

// tailLines is how many of a stream's last lines a failure prints.
const tailLines = 20

// ErrBound marks the error of a command or a poll that ran out of its bound. A case that returns
// one stops its test, so that a dead machine costs one timeout.
var ErrBound = errors.New("hit its bound")

// Cmd is a command and how it runs.
type Cmd struct {
	// Args are the program and its arguments, passed whole, with no shell between.
	Args []string
	// Bound is how long the command may run before its process group gets SIGTERM, as timeout sends.
	// Zero is Bound.
	Bound time.Duration
	// Stdin is the command's input. Nil reads /dev/null.
	Stdin io.Reader
	// Dir is the directory the command runs in, as the shell's (cd DIR && ...). Empty is the test's.
	Dir string
	// Show, where set, gets the command's stdout and stderr as it runs, on one pipe as 2>&1 joins
	// them. Result.Stdout then holds both, in the order written, and Result.Stderr nothing.
	Show io.Writer
}

// Result is what a command left: its output, and how it ended.
type Result struct {
	Args   []string
	Bound  time.Duration
	Stdout string
	Stderr string
	// Code is the exit code, or -1 where the command did not exit by itself. It never started, a
	// signal ended it, or Run cut it at its bound or as its test ended.
	Code int
	// err says why Run set Code to -1.
	err error
}

// Run runs the command with the default Bound.
func Run(ctx context.Context, args ...string) Result {
	return Cmd{Args: args}.Run(ctx)
}

// Run runs the command and waits for it. A failure to start, a stop and an exit code other than
// the one wanted are for the Result's checks to report.
func (c Cmd) Run(ctx context.Context) Result {
	r := Result{Args: c.Args, Bound: c.Bound, Code: -1}
	if r.Bound <= 0 {
		r.Bound = Bound
	}
	if len(c.Args) == 0 {
		r.err = errors.New("a command needs a program")
		return r
	}
	bounded, cancel := context.WithTimeout(ctx, r.Bound)
	defer cancel()
	cmd := exec.CommandContext(bounded, c.Args[0], c.Args[1:]...) //nolint:gosec // a case runs the commands it names
	// The command leads a process group of its own, which the bound ends whole, as timeout does.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM) }
	cmd.WaitDelay = waitDelay
	cmd.Stdin = c.Stdin
	cmd.Dir = c.Dir
	var stdout, stderr bytes.Buffer
	if c.Show != nil {
		joined := io.MultiWriter(&stdout, c.Show)
		cmd.Stdout, cmd.Stderr = joined, joined
	} else {
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
	}
	err := cmd.Run()
	r.Stdout, r.Stderr = stdout.String(), stderr.String()
	switch {
	// A start past the bound or the test's end gives the context's own error, which the next two name.
	case cmd.ProcessState == nil && !errors.Is(err, bounded.Err()):
		r.err = err
	case err != nil && ctx.Err() != nil:
		r.err = fmt.Errorf("was stopped as its test ended: %w", ctx.Err())
	case err != nil && bounded.Err() != nil:
		r.err = fmt.Errorf("%w of %s", ErrBound, r.Bound)
	case !cmd.ProcessState.Exited():
		r.err = fmt.Errorf("died of a %s", cmd.ProcessState)
	default:
		r.Code = cmd.ProcessState.ExitCode()
	}
	return r
}

// Exits returns nil where the command exited with code. Else its error names the command, how it
// ended and the tails of its output, and wraps ErrBound where the command ran out of its bound.
func (r Result) Exits(code int) error {
	if r.err == nil && r.Code == code {
		return nil
	}
	return r.fail(fmt.Sprintf("want exit %d", code))
}

// Refused returns nil where the command was refused: it exited by itself with a code above 0. A
// command that was cut, or that a signal ended, is no refusal. Its error is as Exits gives it.
func (r Result) Refused() error {
	if r.Code > 0 {
		return nil
	}
	return r.fail("want a refusal, an exit above 0")
}

// Ended returns nil where the command exited by itself, with any code. A probe that reads the output
// whatever the exit asks it first, as the output of a command that was cut, or that a signal ended,
// proves nothing. Its error is as Exits gives it.
func (r Result) Ended() error {
	if r.Code >= 0 {
		return nil
	}
	return r.fail("want it to exit by itself")
}

// Empty returns nil where the command exited 0 and printed nothing but newlines to stdout, as the
// shell's [ -z "$(...)" ] holds. incus config get prints a lone newline for a key that is unset.
func (r Result) Empty() error {
	if err := r.Exits(0); err != nil {
		return err
	}
	if r.Text() != "" {
		return r.fail("want no output")
	}
	return nil
}

// Text gives stdout less its trailing newlines, as the shell's $(...) does.
func (r Result) Text() string {
	return strings.TrimRight(r.Stdout, "\n")
}

// fail gives the error of a command that did not end as want says.
func (r Result) fail(want string) error {
	tails := tail("stdout", r.Stdout) + tail("stderr", r.Stderr)
	if r.err != nil {
		return fmt.Errorf("%s %w, %s%s", line(r.Args), r.err, want, tails)
	}
	return fmt.Errorf("%s exited %d, %s%s", line(r.Args), r.Code, want, tails)
}

// line gives the command as a shell would read it, an argument that holds a blank or a quote
// quoted.
func line(args []string) string {
	words := make([]string, len(args))
	for i, arg := range args {
		words[i] = arg
		if arg == "" || strings.ContainsAny(arg, " \t\n'\"\\$") {
			words[i] = strconv.Quote(arg)
		}
	}
	return strings.Join(words, " ")
}

// tail gives a stream's last lines under its name, or nothing for an empty stream.
func tail(name, text string) string {
	text = strings.TrimRight(text, "\n")
	if text == "" {
		return ""
	}
	lines := strings.Split(text, "\n")
	if len(lines) > tailLines {
		name = fmt.Sprintf("%s, its last %d lines", name, tailLines)
		lines = lines[len(lines)-tailLines:]
	}
	return "\n" + name + ":\n  " + strings.Join(lines, "\n  ")
}

// Equal returns nil where got equals want, and else an error that prints both.
func Equal[T comparable](got, want T) error {
	if got == want {
		return nil
	}
	return fmt.Errorf("got %#v, want %#v", got, want)
}
