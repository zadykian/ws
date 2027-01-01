package host

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"regexp"
	"slices"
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

// settled is a case whose unit has no job queued and no run under way.
func settled(unit string) func(context.Context) error {
	return func(ctx context.Context) error {
		if err := empty("systemctl", "list-jobs", "--no-legend", unit)(ctx); err != nil {
			return err
		}
		state, err := text(ctx, "systemctl", "show", "-P", "ActiveState", unit)
		if err != nil {
			return err
		}
		if state != "inactive" && state != "failed" {
			return fmt.Errorf("%s is %s", unit, state)
		}
		return nil
	}
}

// timerOff stops a timer, and waits within bound for the run of its oneshot service under way. A
// stop of the service kills that run, and systemd leaves a oneshot unit failed by a signal. It
// fails on a unit left failed, by the run's result, as the doctor's cases would far from it.
func timerOff(ctx context.Context, bound time.Duration, timer, service string) error {
	if err := e2e.Run(ctx, "systemctl", "stop", timer).Exits(0); err != nil {
		return err
	}
	if err := e2e.Poll(ctx, bound, e2e.Step, settled(service)); err != nil {
		return err
	}
	state, err := text(ctx, "systemctl", "show", "-P", "ActiveState", service)
	if err != nil || state != "failed" {
		return err
	}
	result, _ := said(ctx, "systemctl", "show", "-P", "Result", service)
	return fmt.Errorf("%s stands failed, with the result %q", service, result)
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

// unitHolds is a case whose unit holds each setting, a NAME=VALUE as systemctl show prints it.
func unitHolds(unit string, settings ...string) func(context.Context) error {
	return func(ctx context.Context) error {
		names := make([]string, len(settings))
		for i, s := range settings {
			names[i], _, _ = strings.Cut(s, "=")
		}
		shown, err := text(ctx, "systemctl", "show", "-p", strings.Join(names, ","), unit)
		if err != nil {
			return err
		}
		got := strings.Split(shown, "\n")
		slices.Sort(got)
		return e2e.Equal(strings.Join(got, " "), strings.Join(slices.Sorted(slices.Values(settings)), " "))
	}
}

// said gives the command's stdout less its trailing newlines, whatever its exit code, as the
// shell's $(...) read it. It fails where the command did not exit by itself, as at its bound.
func said(ctx context.Context, args ...string) (string, error) {
	r := e2e.Run(ctx, args...)
	if r.Code < 0 {
		return "", r.Exits(0)
	}
	return r.Text(), nil
}

// missing is a case whose path does not exist, as test ! -e holds.
func missing(path string) func(context.Context) error {
	return func(context.Context) error {
		_, err := os.Stat(path)
		if err == nil {
			return fmt.Errorf("%s exists", path)
		}
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
	}
}

// fileHolds holds where a line of the file holds text, as grep -qF does.
func fileHolds(file, text string) error {
	b, err := os.ReadFile(file) //nolint:gosec // a file of the host's that the case names
	if err != nil {
		return err
	}
	if !strings.Contains(string(b), text) {
		return fmt.Errorf("%s holds no line with %q", file, text)
	}
	return nil
}
