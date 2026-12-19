package guest

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/zadykian/ws/internal/e2e"
)

const (
	// values is main's values file, which the host pushed.
	values = "/etc/ws/values.yml"
	// frame is the guest's mise config of the frame role, whose unit's line a plan drops.
	frame = "/opt/ws/ubuntu/roles/frame/mise.guest.toml"
	// valuesLine is frame's line of the values file's unit.
	valuesLine = `"ws:file/ws-values" = "in-sync"`
)

// failingPlans holds where each plan that must fail does, on the tree in /opt/ws. mise's plan asks
// ws for its units' state before it renders a file, so ws unit read refuses a bad value there.
// mise's plan exits 2 where a part or a unit would change, and 1 where it cannot tell. The values
// file and frame's config, which the plans change, are put back as they were.
func failingPlans(ctx context.Context) (err error) {
	r := e2e.Cmd{Args: []string{"mise", "-C", "/opt/ws", "bootstrap", "plan"}, Bound: planBound, Show: io.Discard}.Run(ctx)
	if err := failsNaming(r, regexp.MustCompile(regexp.QuoteMeta("run it as mise -C /opt/ws/ubuntu/guest")),
		"the plan from /opt/ws must exit 1, naming the guest's run directory"); err != nil {
		return err
	}
	dir, err := os.MkdirTemp("", "ws-plans.")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(dir)) }()
	keep := func(file string) (restore func() error, err error) {
		saved := filepath.Join(dir, filepath.Base(file))
		restore = func() error { return e2e.Run(ctx, "cp", "-p", saved, file).Exits(0) }
		return restore, e2e.Run(ctx, "cp", "-p", file, saved).Exits(0)
	}
	restoreValues, err := keep(values)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, restoreValues()) }()
	if err := appendTo(values, "WS_BASE_SWAPPINESS: 400\n"); err != nil {
		return err
	}
	r = guestPlan(ctx, io.Discard)
	if err := restoreValues(); err != nil {
		return err
	}
	if err := failsNaming(r, regexp.MustCompile(`ws (unit read|ubuntu guest values check): .*WS_BASE_SWAPPINESS is 400`),
		"the plan with a bad value must exit 1 by ws naming WS_BASE_SWAPPINESS"); err != nil {
		return err
	}
	restoreFrame, err := keep(frame)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, restoreFrame()) }()
	if err := dropLine(frame, valuesLine); err != nil {
		return err
	}
	return failsNaming(guestPlan(ctx, os.Stdout), regexp.MustCompile(`(?m)^ws unit verify: `),
		"the plan with a unit's line dropped must exit 1 by ws unit verify")
}

// guestPlan runs mise's plan of the guest, its stdout and stderr joined and shown to show.
func guestPlan(ctx context.Context, show io.Writer) e2e.Result {
	return e2e.Cmd{Args: []string{"mise", "-C", "/opt/ws/ubuntu/guest", "bootstrap", "plan", "--detailed-exitcode"},
		Bound: planBound, Show: show}.Run(ctx)
}

// failsNaming holds where the plan of r exited 1 and its output holds a match of re. Else its
// error says what the plan must do, and holds its output.
func failsNaming(r e2e.Result, re *regexp.Regexp, must string) error {
	if err := r.Exits(1); err != nil {
		return fmt.Errorf("%s: %w", must, err)
	}
	if !re.MatchString(r.Stdout) {
		return fmt.Errorf("%s, and its output holds no match of %s:\n%s", must, re, r.Stdout)
	}
	return nil
}

// appendTo appends text to the file.
func appendTo(file, text string) error {
	f, err := os.OpenFile(file, os.O_APPEND|os.O_WRONLY, 0) //nolint:gosec // a file of ws's that the case names
	if err != nil {
		return err
	}
	_, err = f.WriteString(text)
	return errors.Join(err, f.Close())
}

// dropLine writes the file less each line that is line whole, as grep -vxF does, and fails where it
// holds none.
func dropLine(file, line string) error {
	body, err := os.ReadFile(file) //nolint:gosec // a file of the tree that the case names
	if err != nil {
		return err
	}
	lines := strings.Split(strings.TrimSuffix(string(body), "\n"), "\n")
	if !slices.Contains(lines, line) {
		return fmt.Errorf("%s lacks %s, which the case drops", file, line)
	}
	var kept strings.Builder
	for _, l := range lines {
		if l != line {
			kept.WriteString(l + "\n")
		}
	}
	return os.WriteFile(file, []byte(kept.String()), 0o644) //nolint:gosec // the file exists, so its mode stays
}
