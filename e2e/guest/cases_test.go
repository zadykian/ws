package guest

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/internal/e2e"
)

// ws is main's ws, which the host pushed.
const ws = "/usr/local/bin/ws"

const (
	// setupBound bounds a setup of main. Each took 10 seconds at most in main's run 50017451154.
	// Each bound here fits, with the cases' minute, in the step's -test.timeout of 2 minutes.
	setupBound = 90 * time.Second
	// planBound bounds a plan of main.
	planBound = 90 * time.Second
	// aptBound bounds a run of apt-get, which downloads from mirrors that are at times slow.
	aptBound = 90 * time.Second
)

// TestCases checks main after the host's cases, as root in main, with the ws and the tree that the
// host pushed. Each case takes main as the one before left it. Each case that wants a refusal has a
// control, as a broken setup refuses everything.
//
//nolint:paralleltest // the cases share one machine
func TestCases(t *testing.T) {
	e2e.Gate(t)
	prepare(t)
	forwardPolicy(t)
	guestSecrets(t)
	tools(t)
	fresh(t)
	rex(t)
	claude(t)
	signing(t)
	docker(t)
	containersOTLP(t)
	ports(t)
	kept(t)
	shell(t)
	aptCache(t)
}

// setup runs main's setup on the tree in place, its output shown as it runs, and wants it to exit
// code and print no warning.
func setup(ctx context.Context, bound time.Duration, code int, args ...string) error {
	cmd := e2e.Cmd{Args: append([]string{ws, "ubuntu", "guest", "setup", "--in-place"}, args...),
		Bound: bound, Show: os.Stdout}
	return cmd.Run(ctx).Clean(code)
}

// applies is a case whose setup exits 0 and prints no warning.
func applies(ctx context.Context) error {
	return setup(ctx, setupBound, 0)
}

// plan is a case whose plan exits code and prints no warning.
func plan(code int) func(context.Context) error {
	return func(ctx context.Context) error { return setup(ctx, planBound, code, "--plan") }
}

// halt stops the test where a step outside its cases failed, as the shell's set -e did.
func halt(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// ran is a case whose command exits 0.
func ran(args ...string) func(context.Context) error {
	return func(ctx context.Context) error { return e2e.Run(ctx, args...).Exits(0) }
}

// printing is a case whose command exits 0 and prints want, less its trailing newlines, as the
// shell's test "$(COMMAND)" = WANT.
func printing(want string, args ...string) func(context.Context) error {
	return func(ctx context.Context) error {
		got, err := text(ctx, args...)
		if err != nil {
			return err
		}
		if err := e2e.Equal(got, want); err != nil {
			return fmt.Errorf("%s: %w", strings.Join(args, " "), err)
		}
		return nil
	}
}

// text gives the command's output, less its trailing newlines, where it exits 0.
func text(ctx context.Context, args ...string) (string, error) {
	r := e2e.Run(ctx, args...)
	return r.Text(), r.Exits(0)
}

// refused is a case whose command exits by itself with a code other than 0, as the shell's !
// wanted. A command that hit its bound fails it, and stops the test.
func refused(args ...string) func(context.Context) error {
	return func(ctx context.Context) error {
		if r := e2e.Run(ctx, args...); r.Code <= 0 {
			return r.Exits(1)
		}
		return nil
	}
}
