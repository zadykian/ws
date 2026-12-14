package cli

import (
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/ubuntu/handles"
	"github.com/zadykian/ws/ubuntu/roles/disks"
	"github.com/zadykian/ws/ubuntu/roles/incus"
	"github.com/zadykian/ws/ubuntu/values"
)

// newDisksCmd returns ws ubuntu host disks, the reads that the disks role's checks of the doctor
// run (ubuntu/roles/disks/README.md).
func newDisksCmd(p enginecli.Env) *cobra.Command {
	return enginecli.Group("disks", "read the host's drives, its free space and its guests' snapshots",
		disksSmart(p), disksSpace(p), disksSnapshots(p))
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

func disksSpace(p enginecli.Env) *cobra.Command {
	return &cobra.Command{
		Use:   "space",
		Short: "fail where root or the pool keeps less free than its floor",
		Long: "It prints the share of root's filesystem that stays free, beside its floor in " + hostVars + ". It does " +
			"the same for the pool's space outside its volumes' reservations, and exits 1 where either falls under its floor.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			if p.Euid != 0 {
				return errors.New("run it as root")
			}
			v, err := values.ReadHost(p.Machine, hostVars)
			if err != nil {
				return err
			}
			avail, size, err := disks.RootFree(c.Context(), p.Machine)
			if err != nil {
				return err
			}
			var faults, notes []string
			add := func(s disks.Share) {
				if line, under := s.Line(); under {
					faults = append(faults, line)
				} else {
					notes = append(notes, line)
				}
			}
			add(disks.Share{What: "/", Avail: avail, Size: size, Key: "WS_DISKS_ROOT_FREE_PERCENT", Floor: v.Disks.RootFreePercent})
			avail, unreserved, err := incus.PoolFree(c.Context(), p.Machine)
			if err != nil {
				return err
			}
			if unreserved <= 0 {
				faults = append(faults, "the reservations take the pool "+handles.Pool+" whole")
			} else {
				add(disks.Share{What: "the pool " + handles.Pool + "'s unreserved space", Avail: avail, Size: unreserved,
					Key: "WS_DISKS_POOL_FREE_PERCENT", Floor: v.Disks.PoolFreePercent})
			}
			return report(c.OutOrStdout(), faults, notes, "space: each keeps its floor")
		},
	}
}

func disksSnapshots(p enginecli.Env) *cobra.Command {
	return &cobra.Command{
		Use:   "snapshots",
		Short: "fail where a guest of the list holds no snapshot under two days old",
		Long: "Each guest of WS_INCUS_GUESTS must hold a snapshot under 48 hours old, as Incus takes one daily, or be " +
			"younger than that. A fork takes none, and is left out. It prints a line for each guest that fails, and " +
			"exits 1 where any does.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			if p.Euid != 0 {
				return errors.New("run it as root")
			}
			v, err := values.ReadHost(p.Machine, hostVars)
			if err != nil {
				return err
			}
			all, err := incus.Instances(c.Context(), p.Machine)
			if err != nil {
				return err
			}
			var names []string
			for _, g := range v.Incus.Guests {
				names = append(names, g.Name)
			}
			faults := incus.Stale(all, names, time.Now())
			return verdict(c.OutOrStdout(), faults, fmt.Sprintf("snapshots: the list's %d guests each hold a fresh one", len(names)))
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
