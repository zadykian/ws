package cli

import (
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/zadykian/ws/engine"
	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/ubuntu/values"
)

// valuesChecked is the line of a pass.
const valuesChecked = "ws values: checked"

// valuesSide is what a side's check of its values needs: how the values load, and the mend of a bad
// one in the machine's own file.
type valuesSide struct {
	load func(m effect.Machine) error
	mend string
}

// guestValues is the guest's values. Its file is the host's copy, which the host's next setup writes
// again, so the mend is on the host.
var guestValues = valuesSide{
	load: func(m effect.Machine) error { _, err := values.Load(m, guestVars); return err },
	mend: "edit " + values.GuestsDir + "/GUEST/values.yml on the host, and run ws ubuntu host setup there, which writes this file again",
}

// hostValues is the host's values, with its own keys.
var hostValues = valuesSide{
	load: func(m effect.Machine) error { _, err := values.LoadHost(m, hostVars); return err },
	mend: "edit " + hostVars + " by hand",
}

// newValuesCmd returns ws ubuntu host values, which checks the host's values.
func newValuesCmd(p enginecli.Env) *cobra.Command {
	return enginecli.Group("values", "check the host's values", &cobra.Command{
		Use:   "check",
		Short: "refuse a bad value of " + hostVars,
		Long: "A missing file passes, with the defaults, and a bad value fails, naming its key and its rule. " +
			"Setup checks the values first, so that a bad one stops a run or a plan of it before any write.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			if err := checkValues(p.Machine, hostValues); err != nil {
				return err
			}
			_, err := fmt.Fprintln(c.OutOrStdout(), valuesChecked)
			return err
		},
	})
}

// checkValues loads the values as each command does. A bad value fails with its key, its rule and the
// mend of the file that holds it.
func checkValues(m effect.Machine, side valuesSide) error {
	err := side.load(m)
	if err == nil {
		return nil
	}
	mend := side.mend
	if other, ok := errors.AsType[*values.FileError](err); ok {
		mend = other.Mend
	}
	return fmt.Errorf("%w: %s", err, mend)
}

// linesOf returns the lines that the command at path prints on out.
func linesOf(out effect.Out, path string) engine.Lines {
	return engine.Lines{Out: out, Prog: path, Seen: map[string]bool{}}
}
