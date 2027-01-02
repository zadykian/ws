package incus

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/zadykian/ws/engine/core/effect"
)

// Exec runs ws's commands in one instance, a guest or a fork. The root there controls what each
// answers, so each ends at its work's limit and keeps no more than its cap. An error names the
// instance and is safe to print.
type Exec struct {
	M effect.Machine
	// Name is the instance's.
	Name string
}

// Work is a kind of command in an instance.
type Work struct {
	// name is the work's in an error.
	name  string
	limit time.Duration
	// most is how many bytes of its standard output the command keeps as its answer. Output past it
	// fails, as a cut answer would read as a difference. A most of 0 drops the output.
	most int
	// stdin is the command's standard input.
	stdin []byte
}

// outputCap is how much an instance may print as an answer, but where UpTo raises it. A command's
// standard error loses its middle past it, as it only goes in an error.
const outputCap = 64 << 10

// The kinds of work. Boot covers a first boot, cloud-init and its packages. A boot, a plan and a
// push answer by their exit status alone.
var (
	Boot  = Work{name: "boot", limit: 15 * time.Minute}
	Probe = Work{name: "probe", limit: time.Minute, most: outputCap}
	Plan  = Work{name: "plan", limit: 15 * time.Minute}
	// Read is one of the doctor's, so that a guest that hangs leaves its check time for the others.
	Read = Work{name: "read", limit: 10 * time.Second, most: outputCap}
	Push = Work{name: "push", limit: 2 * time.Minute}
	// Search reads a fork's whole root filesystem for repositories, and prints each path that git's
	// status names in them.
	Search = Work{name: "search", limit: 5 * time.Minute, most: 4 << 20}
	// List is Incus's own list of its instances: one of 1024 forks may take a while.
	List = Work{name: "list", limit: time.Minute}
	// setupRun is a guest's whole setup, whose lines show as they come.
	setupRun = Work{name: "setup", limit: time.Hour}
)

// UpTo returns the work with its cap raised to most bytes.
func (w Work) UpTo(most int) Work {
	w.most = most
	return w
}

// fed returns the work with data as its command's standard input.
func (w Work) fed(data []byte) Work {
	w.stdin = data
	return w
}

// Run runs argv in the instance and returns its standard output. An exit status above 0 is an
// *Exit. What it printed comes beside an error too, but for output past the cap.
func (e Exec) Run(ctx context.Context, w Work, argv ...string) ([]byte, error) {
	var out []byte
	err := e.within(ctx, w, func(ctx context.Context) (err error) {
		out, err = e.stream(ctx, w, argv...)
		return err
	})
	return out, err
}

// Script is Run of a shell script, with args as its $1 on.
func (e Exec) Script(ctx context.Context, w Work, script string, args ...string) ([]byte, error) {
	return e.Run(ctx, w, append([]string{"sh", "-c", script, "sh"}, args...)...)
}

// within runs act within the work's limit, and returns its error with the instance and the work
// named, and the limit where that ended it.
func (e Exec) within(ctx context.Context, w Work, act func(context.Context) error) error {
	bounded, cancel := context.WithTimeout(ctx, w.limit)
	defer cancel()
	err := act(bounded)
	switch {
	case err == nil:
		return nil
	case ctx.Err() == nil && bounded.Err() != nil:
		return shown{fmt.Errorf("the instance %s: the %s did not end in %s: %w", e.Name, w.name, w.limit, err)}
	}
	return shown{fmt.Errorf("the instance %s: the %s failed: %w", e.Name, w.name, err)}
}

// stream runs argv in the instance, and stops it once it prints past the work's cap.
func (e Exec) stream(ctx context.Context, w Work, argv ...string) ([]byte, error) {
	streams, ok := e.M.(effect.Streams)
	if !ok {
		return nil, errors.New("this machine streams no command")
	}
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	out, errs := &kept{most: w.most, past: stop}, &ends{half: outputCap / 2}
	spec := effect.StreamSpec{Stderr: errs}
	if w.stdin != nil {
		spec.Stdin = bytes.NewReader(w.stdin)
	}
	if w.most > 0 {
		spec.Stdout = out
	}
	exit, err := streams.Stream(ctx, spec, "incus", append([]string{"exec", e.Name, "--"}, argv...)...)
	switch {
	case out.over:
		return nil, fmt.Errorf("it printed past %d bytes", w.most)
	case err != nil:
		return out.buf, err
	case exit != 0:
		return out.buf, &Exit{Code: exit, Stderr: strings.TrimSpace(printable(errs.String()))}
	}
	return out.buf, nil
}

// kept keeps the first most bytes written to it, and calls past as more come.
type kept struct {
	buf  []byte
	most int
	past func()
	over bool
}

func (k *kept) Write(p []byte) (int, error) {
	room := min(len(p), k.most-len(k.buf))
	k.buf = append(k.buf, p[:room]...)
	if room < len(p) {
		k.over = true
		k.past()
	}
	return len(p), nil
}

// ends keeps the first half bytes written to it and the last, as a long standard error holds its
// cause at either end.
type ends struct {
	first, last []byte
	half        int
	dropped     int
}

func (e *ends) Write(p []byte) (int, error) {
	room := min(len(p), e.half-len(e.first))
	e.first = append(e.first, p[:room]...)
	e.last = append(e.last, p[room:]...)
	if past := len(e.last) - e.half; past > 0 {
		e.dropped += past
		e.last = append(e.last[:0], e.last[past:]...)
	}
	return len(p), nil
}

// String returns the two ends, with the count of the bytes dropped between them.
func (e *ends) String() string {
	if e.dropped == 0 {
		return string(e.first) + string(e.last)
	}
	return fmt.Sprintf("%s ... %d bytes dropped ... %s", e.first, e.dropped, e.last)
}

// Exit is the exit status, above 0, of a command that ran in an instance.
type Exit struct {
	Code int
	// Stderr is what the command wrote there, or both ends of a long one, safe to print.
	Stderr string
}

func (e *Exit) Error() string {
	if e.Stderr == "" {
		return fmt.Sprintf("exit status %d", e.Code)
	}
	return fmt.Sprintf("exit status %d: %s", e.Code, e.Stderr)
}

// Is reports a script's answer that its path is missing.
func (e *Exit) Is(target error) bool { return target == errMissing && e.Code == missing }

// errMissing is what a script's error is where its path is missing in the instance.
var errMissing = errors.New("missing in the instance")

// missing is the exit status of a script whose path is missing.
const missing = 3

// shown is an error that a terminal may print. The root of an instance controls what the error
// quotes of its standard error, so the text keeps no control character.
type shown struct{ err error }

func (e shown) Error() string { return printable(e.err.Error()) }
func (e shown) Unwrap() error { return e.err }

// printable drops the control characters of s but the tab: an escape sequence from a guest, such as
// one that writes the operator's clipboard, then prints as plain text.
func printable(s string) string {
	return strings.Map(func(r rune) rune {
		if r != '\t' && unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
}
