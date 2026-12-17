package host

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/zadykian/ws/internal/e2e"
)

// The calls and probes that the host's cases share. A command runs with the harness's bound of a
// minute unless it says otherwise.

// loud runs a long command, its output shown as it runs, and wants it to exit 0.
func loud(ctx context.Context, bound time.Duration, args ...string) error {
	return e2e.Cmd{Args: args, Bound: bound, Show: os.Stdout}.Run(ctx).Exits(0)
}

// fileIs is a case whose file holds want, less its trailing blanks.
func fileIs(file, want string) func(context.Context) error {
	return func(context.Context) error {
		got, err := os.ReadFile(file) //nolint:gosec // a file of the kernel's that the case names
		if err != nil {
			return err
		}
		if err := e2e.Equal(strings.TrimSpace(string(got)), want); err != nil {
			return fmt.Errorf("%s: %w", file, err)
		}
		return nil
	}
}
