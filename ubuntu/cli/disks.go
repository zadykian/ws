package cli

import (
	"errors"
	"fmt"
	"io"

	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/ubuntu/roles/disks"
)

// newDisksCmd returns ws ubuntu host disks, the reads that the disks role's checks of the doctor
// run (ubuntu/roles/disks/README.md).
func newDisksCmd(p enginecli.Env) *cobra.Command {
	return enginecli.Group("disks", "read the host's drives", disksSmart(p))
}

func disksSmart(p enginecli.Env) *cobra.Command {
	return &cobra.Command{
		Use:   "smart",
		Short: "fail where SMART reports a drive failing",
		Long: "It reads each drive's health by smartctl, and leaves a drive in standby asleep. It prints a line for " +
			"each drive that fails, and a note for one with no status, and exits 1 where any fails. A host whose " +
			"smartd skips itself, as a virtual machine, passes with a note.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			if p.Euid != 0 {
				return errors.New("run it as root")
			}
			faults, notes, err := disks.Smart(c.Context(), p.Machine)
			if err != nil {
				return err
			}
			return report(c.OutOrStdout(), faults, notes, "smart: no drive reports failing")
		},
	}
}

// report prints a read's notes, then its faults as verdict does.
func report(w io.Writer, faults, notes []string, pass string) error {
	for _, n := range notes {
		if _, err := fmt.Fprintln(w, n); err != nil {
			return err
		}
	}
	return verdict(w, faults, pass)
}
