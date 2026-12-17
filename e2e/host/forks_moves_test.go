package host

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/internal/e2e"
)

// The calls that the real machine's checks of forks share, which ubuntu/checks/forks-lib.sh held.
// They read the host's list of forks and act on main's forks, as a person on the host would.

// checkStep is how often a poll of those checks runs its probe, as their waits did.
const checkStep = 3 * time.Second

// stopBound bounds a stop of forks by the host, which may stop several at once.
const stopBound = 5 * time.Minute

// hostRows gives the host's list of forks, a line a fork: its name, its parent, its label, its
// state and its directory.
func hostRows(ctx context.Context) ([][]string, error) {
	r := hostForks(ctx, "list")
	if err := r.Exits(0); err != nil {
		return nil, err
	}
	var rows [][]string
	for line := range strings.Lines(r.Stdout) {
		if f := strings.Fields(line); len(f) > 0 {
			rows = append(rows, f)
		}
	}
	return rows, nil
}

// field gives the row's field at, or "" where the row is shorter.
func field(row []string, at int) string {
	if at < len(row) {
		return row[at]
	}
	return ""
}

// listedAs is a case that holds where the host lists main's fork of the label in the state.
func listedAs(label, state string) func(context.Context) error {
	return func(ctx context.Context) error {
		rows, err := hostRows(ctx)
		if err != nil {
			return err
		}
		for _, row := range rows {
			if field(row, 1) == "main" && field(row, 2) == label && field(row, 3) == state {
				return nil
			}
		}
		return fmt.Errorf("the host lists no fork of main labelled %s that is %s", label, state)
	}
}

// nameOf gives the name of main's fork of the label, by the host's list, or "" where it lists none.
func nameOf(ctx context.Context, label string) (string, error) {
	rows, err := hostRows(ctx)
	if err != nil {
		return "", err
	}
	for _, row := range rows {
		if field(row, 1) == "main" && field(row, 2) == label {
			return row[0], nil
		}
	}
	return "", nil
}

// labelsOf gives the labels of main's own forks that start with the prefix, one check's.
func labelsOf(ctx context.Context, prefix string) ([]string, error) {
	rows, err := hostRows(ctx)
	if err != nil {
		return nil, err
	}
	var labels []string
	for _, row := range rows {
		if field(row, 1) == "main" && strings.HasPrefix(field(row, 2), prefix) {
			labels = append(labels, row[2])
		}
	}
	return labels, nil
}

// sweep removes each of main's forks that one check made, by its prefix, with the forks below it.
// It fails nothing, as the shell's sweep did.
func sweep(ctx context.Context, prefix string) {
	labels, _ := labelsOf(ctx, prefix)
	drop(ctx, labels...)
}

// forkIn gives the arguments that run the command in main's fork of the label, made as it runs,
// as root with no session's env.
func forkIn(label string, args ...string) []string {
	return inAt("main", append([]string{"fork", "--label", label, "--"}, args...)...)
}

// forkRun runs the command in main's fork of the label, made as it runs, within the bound.
func forkRun(ctx context.Context, bound time.Duration, label string, args ...string) e2e.Result {
	return e2e.Cmd{Args: forkIn(label, args...), Bound: bound}.Run(ctx)
}

// stopped is a case in which the host stops its forks of the names.
func stopped(names ...string) func(context.Context) error {
	return func(ctx context.Context) error {
		args := append([]string{ws, "ubuntu", "host", "forks", "stop"}, names...)
		return e2e.Cmd{Args: args, Bound: stopBound}.Run(ctx).Exits(0)
	}
}

// trialValues sets the host's values for one check by the sed script, and puts the saved file
// back as the test ends, with a reload. A failure to set them stops the test.
func trialValues(t *testing.T, script string) {
	t.Helper()
	saved := t.TempDir() + "/values.yml"
	halt(t, e2e.Run(t.Context(), "cp", valuesFile, saved).Exits(0))
	e2e.Cleanup(t, 2*e2e.Bound, func(ctx context.Context) {
		if e2e.Run(ctx, "cp", saved, valuesFile).Exits(0) == nil {
			hostForks(ctx, "reload")
		}
	})
	halt(t, e2e.Run(t.Context(), "sed", "-i", script, valuesFile).Exits(0))
}
