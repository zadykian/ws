package cli

import (
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/zadykian/ws/engine"
	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/ubuntu/fault"
)

// verdict prints a check's problems, a line each, and exits 1 where any stands. With none it prints
// pass. The doctor runs the check and discards its output, so a person runs it to read the lines.
func verdict(w io.Writer, problems []string, pass string) error {
	if len(problems) == 0 {
		_, err := fmt.Fprintln(w, pass)
		return err
	}
	if _, err := fmt.Fprintln(w, strings.Join(problems, "\n")); err != nil {
		return err
	}
	return engine.ExitStatus{Code: 1}
}

// report prints a read's notes, then its faults as verdict does. As root it then writes the faults'
// subjects for the doctor's check called check, which the host's bot names and compares.
func report(c *cobra.Command, p enginecli.Env, check string, faults []fault.Fault, notes []string, pass string) error {
	w := c.OutOrStdout()
	for _, n := range notes {
		if _, err := fmt.Fprintln(w, n); err != nil {
			return err
		}
	}
	err := verdict(w, fault.Texts(faults), pass)
	if len(faults) == 0 || p.Euid != 0 {
		return err
	}
	if werr := fault.Write(p.Machine, check, faults); werr != nil {
		return fmt.Errorf("the subjects of the check %s go unwritten: %w", check, werr)
	}
	return err
}
