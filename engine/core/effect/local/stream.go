package local

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"slices"
	"strings"
	"syscall"

	"github.com/zadykian/ws/engine/core/effect"
)

// Stream runs the command with its three streams apart, or on one pseudo-terminal where spec has a
// TTY. ctx's end sends it SIGTERM, and a kill once killGrace has passed.
func (m OSMachine) Stream(ctx context.Context, spec effect.StreamSpec, name string, args ...string) (int, error) {
	cmd := exec.CommandContext(ctx, name, args...) //nolint:gosec // the caller names the command
	env := slices.DeleteFunc(m.environ(), func(e string) bool { return strings.HasPrefix(e, "TERM=") })
	cmd.Env = withEnv(env, spec.Env)
	cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGTERM) }
	cmd.WaitDelay = killGrace
	if spec.TTY != nil {
		return streamTTY(ctx, cmd, spec)
	}
	cmd.Stdout, cmd.Stderr = spec.Stdout, spec.Stderr
	var stdin io.WriteCloser
	switch f, isFile := spec.Stdin.(*os.File); {
	case isFile:
		// A copy would read a terminal at once, and its SIGTTIN would stop ws as a background job
		// where the command reads nothing. A file is the command's own, as a shell's job gets it.
		cmd.Stdin = f
	case spec.Stdin != nil:
		var err error
		if stdin, err = cmd.StdinPipe(); err != nil {
			return -1, err
		}
	}
	if err := cmd.Start(); err != nil {
		return -1, commandError(cmd, err)
	}
	if stdin != nil {
		// Wait waits for no read of Stdin, which a caller's stream may hold up past the command's
		// end.
		go func() {
			_, _ = io.Copy(stdin, spec.Stdin)
			_ = stdin.Close()
		}()
	}
	return exitOf(ctx, cmd, cmd.Wait())
}

// exitOf returns the code of the command that ended, 128 and the signal's number where a signal
// ended it, and ctx's error where ctx ended it.
func exitOf(ctx context.Context, cmd *exec.Cmd, err error) (int, error) {
	code := -1
	if ps := cmd.ProcessState; ps != nil {
		code = ps.ExitCode()
		if ws, ok := ps.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
			code = 128 + int(ws.Signal())
		}
	}
	var exit *exec.ExitError
	switch {
	case ctx.Err() != nil:
		return code, ctx.Err()
	case err == nil, errors.Is(err, exec.ErrWaitDelay), errors.As(err, &exit):
		return code, nil
	}
	return code, commandError(cmd, err)
}
