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

// newValuesCmd returns ws ubuntu host values, which checks the host's values and its guests'.
func newValuesCmd(p enginecli.Env) *cobra.Command {
	return enginecli.Group("values", "check the values of the host and its guests", &cobra.Command{
		Use:   "check",
		Short: "refuse a bad value of the host's file or a guest's",
		Long: "It reads " + hostVars + " and the " + values.GuestsDir + "/GUEST/values.yml of each guest that the host " +
			"lists. A missing file passes, with the defaults, and a bad value fails, naming its file, its key and its " +
			"rule. Setup refuses the same before any write, except most bad values of a guest's file, which stop it later, " +
			"at the unit that reads them.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			if err := errors.Join(checkValues(p.Machine, hostValues), checkGuests(p.Machine)); err != nil {
				return err
			}
			_, err := fmt.Fprintln(c.OutOrStdout(), valuesChecked)
			return err
		},
	})
}

// checkGuests refuses each guest's file on the host that does not read, all at once. Setup leaves one
// to the first unit that reads it, so that the units before it apply. checkValues names a bad host's file.
func checkGuests(m effect.Machine) error {
	var errs []error
	if h, err := values.ReadHost(m, hostVars); err == nil {
		for _, g := range h.Incus.Guests {
			if _, err := g.Load(m).Own(); err != nil {
				errs = append(errs, fmt.Errorf("%w: edit %s by hand", err, g.File()))
			}
		}
	}
	return errors.Join(errs...)
}

// checkValues loads the values as each command does. A bad value fails with its key, its rule and the
// mend of the file that holds it.
func checkValues(m effect.Machine, side valuesSide) error {
	err := side.load(m)
	if err == nil {
		return nil
	}
	if _, ok := errors.AsType[*values.FileError](err); ok {
		return err
	}
	return fmt.Errorf("%w: %s", err, side.mend)
}

// linesOf returns the lines that the command at path prints on out.
func linesOf(out effect.Out, path string) engine.Lines {
	return engine.Lines{Out: out, Prog: path, Seen: map[string]bool{}}
}
