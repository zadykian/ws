package host

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// The stops and the reads of check 19's forks, by the host's list.

// stopLabel is a case in which the host stops main's fork of the label, by its name.
func stopLabel(label string) func(context.Context) error {
	return func(ctx context.Context) error {
		name, err := nameOf(ctx, label)
		if err != nil {
			return err
		}
		return stopped(name)(ctx)
	}
}

var (
	// fork19 matches the label of a fork that made makes for check 19.
	fork19 = regexp.MustCompile(`^ws-check-19-f[0-9]+$`)
	// top19 matches the label of any fork of check 19 right below main: made's, and those of the
	// creates after them.
	top19 = regexp.MustCompile(`^ws-check-19-`)
)

// runningLabel gives the label of the first of main's running forks whose label matches, or ""
// where none runs. A create at total removes the oldest clean and idle fork, which may run, so no
// label is sure to be left.
func runningLabel(ctx context.Context, labels *regexp.Regexp) (string, error) {
	rows, err := hostRows(ctx)
	if err != nil {
		return "", err
	}
	for _, row := range rows {
		if field(row, 1) == "main" && labels.MatchString(field(row, 2)) && field(row, 3) == "running" {
			return row[2], nil
		}
	}
	return "", nil
}

// stopOne stops a fork of the check that still runs, as a person would.
func stopOne(ctx context.Context) error {
	label, err := runningLabel(ctx, fork19)
	if err != nil {
		return err
	}
	if label == "" {
		return errors.New("no fork of the checks runs")
	}
	return stopLabel(label)(ctx)
}

// ours19 gives the names of main's forks of check 19 and of those right below them, in the host's
// order. Where state is set, it gives those in the state alone. Another check's forks stay out.
func ours19(ctx context.Context, state string) ([]string, error) {
	rows, err := hostRows(ctx)
	if err != nil {
		return nil, err
	}
	top := map[string]bool{}
	for _, row := range rows {
		if strings.HasPrefix(field(row, 2), "ws-check-19-") && field(row, 1) == "main" {
			top[row[0]] = true
		}
	}
	var names []string
	for _, row := range rows {
		ours := strings.HasPrefix(field(row, 2), "ws-check-19-") && (field(row, 1) == "main" || top[field(row, 1)])
		if ours && (state == "" || field(row, 3) == state) {
			names = append(names, row[0])
		}
	}
	return names, nil
}

// stopOurs stops each fork of check 19 that runs, the deepest first, and no other fork.
func stopOurs(ctx context.Context) error {
	names, err := ours19(ctx, "running")
	if err != nil || len(names) == 0 {
		return err
	}
	slices.Reverse(names)
	return stopped(names...)(ctx)
}

// nest19 tries a fork below depth, in a fork of a running fork of check 19. An empty label would
// make a new fork of main, which no sweep finds. The parent may be a later create's, as the create
// at total may have removed a running fork of made's, and the stops took the rest.
func nest19(ctx context.Context) error {
	parent, err := runningLabel(ctx, top19)
	if err != nil {
		return err
	}
	if parent == "" {
		return errors.New("no fork of the check runs to nest in")
	}
	return forkRun(ctx, boot, parent, ws, "ubuntu", "guest", "fork", "run", "--label", "ws-check-19-d2", "--",
		ws, "ubuntu", "guest", "fork", "run", "--label", "ws-check-19-d3", "--", "true").Exits(77)
}

// bornLines gives the birth and the name of each fork of check 19, a line each, sorted. A create at
// total takes the oldest by that order: the birth, then the name by bytes.
func bornLines(ctx context.Context) ([]string, error) {
	names, err := ours19(ctx, "")
	if err != nil {
		return nil, err
	}
	lines := make([]string, 0, len(names))
	for _, name := range names {
		born, err := text(ctx, "incus", "config", "get", name, "user.ws.born")
		if err != nil {
			return nil, err
		}
		lines = append(lines, born+" "+name)
	}
	slices.Sort(lines)
	return lines, nil
}

// oldestWent holds where the first of the born lines, the oldest fork, is the one fork of them that
// the host's list lost since.
func oldestWent(ctx context.Context, born []string) error {
	if len(born) == 0 {
		return errors.New("no fork of the check was born before the create")
	}
	rows, err := hostRows(ctx)
	if err != nil {
		return err
	}
	listed := map[string]bool{}
	for _, row := range rows {
		listed[row[0]] = true
	}
	var gone []string
	for _, line := range born {
		_, name, _ := strings.Cut(line, " ")
		if !listed[name] {
			gone = append(gone, name)
		}
	}
	slices.Sort(gone)
	_, oldest, _ := strings.Cut(born[0], " ")
	if len(gone) != 1 || gone[0] != oldest {
		return fmt.Errorf("the forks gone: %q, the oldest was %s", gone, oldest)
	}
	return nil
}
