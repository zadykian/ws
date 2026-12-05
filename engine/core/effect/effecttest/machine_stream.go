package effecttest

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/zadykian/ws/engine/core/effect"
)

// Streamer plays a streamed command in a test: it reads and writes spec's streams as the command
// would, and returns its exit code.
type Streamer func(ctx context.Context, spec effect.StreamSpec) (int, error)

// ExitError is a command's exit with a code, as an *exec.ExitError reports one.
type ExitError int

func (e ExitError) Error() string { return fmt.Sprintf("exit status %d", int(e)) }

// ExitCode is the command's exit code.
func (e ExitError) ExitCode() int { return int(e) }

// Stream records "stream NAME ARGS". Streamers' function of the command line plays it. Else the
// line's Result writes its Out to Stdout and gives the code of an error that has one: any other
// error fails the stream.
func (m *Machine) Stream(ctx context.Context, spec effect.StreamSpec, name string, args ...string) (int, error) {
	line := strings.Join(append([]string{name}, args...), " ")
	m.mu.Lock()
	play := m.Streamers[line]
	if play != nil {
		m.Calls = append(m.Calls, "stream "+line)
	}
	m.mu.Unlock()
	if play != nil {
		return play(ctx, spec)
	}
	out, err := m.run("stream", name, args)
	if spec.Stdout != nil {
		if _, werr := spec.Stdout.Write(out); werr != nil {
			return -1, werr
		}
	}
	var exit interface{ ExitCode() int }
	switch {
	case err == nil:
		return 0, nil
	case errors.As(err, &exit):
		return exit.ExitCode(), nil
	}
	return -1, err
}
