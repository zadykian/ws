package host

import (
	"context"
	"fmt"
	"os"
	"regexp"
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

// lines gives the lines of the command's stdout that match re, where it exits 0.
func lines(ctx context.Context, re *regexp.Regexp, args ...string) ([]string, error) {
	r := e2e.Run(ctx, args...)
	if err := r.Exits(0); err != nil {
		return nil, err
	}
	var matched []string
	for line := range strings.Lines(r.Stdout) {
		if line = strings.TrimSuffix(line, "\n"); re.MatchString(line) {
			matched = append(matched, line)
		}
	}
	return matched, nil
}

// matches is a case whose command exits 0 and prints n lines that match re.
func matches(n int, re *regexp.Regexp, args ...string) func(context.Context) error {
	return func(ctx context.Context) error {
		matched, err := lines(ctx, re, args...)
		if err != nil {
			return err
		}
		if err := e2e.Equal(len(matched), n); err != nil {
			return fmt.Errorf("lines of %s that match %s: %w, of %q", strings.Join(args, " "), re, err, matched)
		}
		return nil
	}
}

// holds is a case whose command exits 0 and prints a line that matches re.
func holds(re *regexp.Regexp, args ...string) func(context.Context) error {
	return func(ctx context.Context) error {
		matched, err := lines(ctx, re, args...)
		if err != nil {
			return err
		}
		if len(matched) == 0 {
			return fmt.Errorf("%s printed no line that matches %s", strings.Join(args, " "), re)
		}
		return nil
	}
}

// lacks is a case whose command exits 0 and prints no line that matches re.
func lacks(re *regexp.Regexp, args ...string) func(context.Context) error {
	return matches(0, re, args...)
}

// sameAs holds where the command exits 0 and prints the file's bytes, as cmp - FILE does.
func sameAs(ctx context.Context, file string, args ...string) error {
	r := e2e.Run(ctx, args...)
	if err := r.Exits(0); err != nil {
		return err
	}
	want, err := os.ReadFile(file) //nolint:gosec // a file of ws's that the case names
	if err != nil {
		return err
	}
	if r.Stdout != string(want) {
		return fmt.Errorf("%s printed %q, want %s's %q", strings.Join(args, " "), r.Stdout, file, want)
	}
	return nil
}

// same is a case of sameAs.
func same(file string, args ...string) func(context.Context) error {
	return func(ctx context.Context) error { return sameAs(ctx, file, args...) }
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
