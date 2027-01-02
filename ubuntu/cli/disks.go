package cli

import (
	"errors"
	"fmt"
	"time"

	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/ubuntu/fault"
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
			"each drive that fails or gives no answer, and a note for one with no status, and exits 1 where any fails. " +
			"A host whose smartd skips itself, as a virtual machine, passes with a note.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			if p.Euid != 0 {
				return errors.New("run it as root")
			}
			faults, notes, err := disks.Smart(c.Context(), p.Machine)
			if err != nil {
				return err
			}
			return report(c, p, "disks-smart", faults, notes, "smart: no drive reports failing")
		},
	}
}

func disksSpace(p enginecli.Env) *cobra.Command {
	return &cobra.Command{
		Use:   "space",
		Short: "fail where root or the pool keeps less free than its floor",
		Long: "It prints the share of root's filesystem that stays free, beside its floor in " + hostVars + ". It does " +
			"the same for the pool's space outside its volumes' reservations, and exits 1 where either falls under its floor or cannot be read.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			if p.Euid != 0 {
				return errors.New("run it as root")
			}
			v, err := values.ReadHost(p.Machine, hostVars)
			if err != nil {
				return err
			}
			var faults []fault.Fault
			var notes []string
			// A failed read is a fault of its own part, as an error would drop what the other part shows.
			add := func(subject string, s disks.Share, err error) {
				if err != nil {
					faults = append(faults, fault.Fault{Subject: subject, Text: err.Error()})
				} else if line, under := s.Line(); under {
					faults = append(faults, fault.Fault{Subject: subject, Text: line})
				} else {
					notes = append(notes, line)
				}
			}
			avail, size, err := disks.RootFree(c.Context(), p.Machine)
			add("/", disks.Share{What: "/", Avail: avail, Size: size, Key: "WS_DISKS_ROOT_FREE_PERCENT", Floor: v.Disks.RootFreePercent}, err)
			avail, unreserved, err := incus.PoolFree(c.Context(), p.Machine)
			const pool = "the pool " + handles.Pool
			if err == nil && unreserved <= 0 {
				faults = append(faults, fault.Fault{Subject: pool, Text: "the reservations take the pool " + handles.Pool + " whole"})
			} else {
				add(pool, disks.Share{What: pool + "'s unreserved space", Avail: avail, Size: unreserved,
					Key: "WS_DISKS_POOL_FREE_PERCENT", Floor: v.Disks.PoolFreePercent}, err)
			}
			return report(c, p, "disks-space", faults, notes, "space: each keeps its floor")
		},
	}
}

func disksSnapshots(p enginecli.Env) *cobra.Command {
	return &cobra.Command{
		Use:   "snapshots",
		Short: "fail where a guest of the list holds no snapshot under two days old",
		Long: "Each guest of WS_INCUS_GUESTS must hold a snapshot under 48 hours old, as Incus takes one daily, or be " +
			"younger than that. A fork takes none, and is left out. It prints a line for each guest that fails or " +
			"that Incus cannot read, and exits 1 where any does.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			if p.Euid != 0 {
				return errors.New("run it as root")
			}
			v, err := values.ReadHost(p.Machine, hostVars)
			if err != nil {
				return err
			}
			var faults []fault.Fault
			var held []incus.Full
			var read []string
			for _, name := range v.Incus.GuestNames() {
				one, ok, err := incus.ReadFull(c.Context(), p.Machine, name)
				// A failed read is a fault of its own guest, as an error would drop the other guests' faults.
				if err != nil {
					faults = append(faults, fault.Fault{Subject: name, Text: name + ": " + err.Error()})
					continue
				}
				read = append(read, name)
				if ok {
					held = append(held, one)
				}
			}
			faults = append(faults, incus.Stale(held, read, time.Now())...)
			return report(c, p, "disks-snapshots", faults, nil, fmt.Sprintf("snapshots: the list's %d guests each hold a fresh one", len(v.Incus.Guests)))
		},
	}
}
