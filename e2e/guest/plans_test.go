package guest

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"

	"github.com/zadykian/ws/internal/e2e"
)

// values is main's values file, which the host pushed.
const values = "/etc/ws/values.yml"

// failingPlans holds where each plan that must fail does, on the tree in /opt/ws. mise's plan asks
// ws for its units' state, so ws unit read refuses a bad value there. mise's plan exits 2 where a
// part or a unit would change, and 1 where it cannot tell. The case puts back the values file,
// which it changes.
func failingPlans(ctx context.Context) (err error) {
	r := e2e.Cmd{Args: []string{"mise", "-C", "/opt/ws", "bootstrap", "plan"}, Bound: planBound, Show: io.Discard}.Run(ctx)
	if err := failsNaming(r, regexp.MustCompile(regexp.QuoteMeta("run mise in /opt/ws/ubuntu/guest")),
		"the plan from /opt/ws must exit 1, naming the guest's run directory"); err != nil {
		return err
	}
	dir, err := os.MkdirTemp("", "ws-plans.")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(dir)) }()
	saved := filepath.Join(dir, "values.yml")
	if err := e2e.Run(ctx, "cp", "-p", values, saved).Exits(0); err != nil {
		return err
	}
	defer func() { err = errors.Join(err, e2e.Run(ctx, "cp", "-p", saved, values).Exits(0)) }()
	if err := appendTo(values, "WS_REVIEW: {parallel: 0}\n"); err != nil {
		return err
	}
	r = e2e.Cmd{Args: []string{"mise", "-C", "/opt/ws/ubuntu/guest", "bootstrap", "plan", "--detailed-exitcode"},
		Bound: planBound, Show: io.Discard}.Run(ctx)
	return failsNaming(r, regexp.MustCompile(`ws unit read: .*WS_REVIEW\.parallel is 0`),
		"the plan with a bad value must exit 1 by ws naming WS_REVIEW")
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
