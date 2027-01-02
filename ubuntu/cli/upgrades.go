package cli

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"time"

	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/ubuntu/fault"
	"github.com/zadykian/ws/ubuntu/roles/base"
	"github.com/zadykian/ws/ubuntu/roles/docker"
	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
	"github.com/zadykian/ws/ubuntu/roles/incus"
	"github.com/zadykian/ws/ubuntu/values"
	"github.com/zadykian/ws/ubuntu/work"
)

// newHostUpgradesCmd returns ws ubuntu host upgrades. socket is the host's own of the fork service.
func newHostUpgradesCmd(p enginecli.Env, u effect.Units, socket string) *cobra.Command {
	return enginecli.Group("upgrades", "upgrade the host at night, once nothing works there",
		upgradesRun(p, "upgrade an idle host, and reboot it where that is due",
			"Where ws ubuntu host work finds nothing, it starts apt's daily upgrade, once a day. It then probes again, "+
				"and reboots the host at once where /run/reboot-required stands. Where work runs, it changes nothing and "+
				"exits 0, and the next hour of ws-upgrade.timer tries again.",
			func() base.Night {
				return base.Night{M: p.Machine, U: u, Reboots: true, Now: time.Now(),
					Probe: func(ctx context.Context) work.Report { return work.Host(ctx, p.Machine, socket) }}
			}), upgradesCheck(p))
}

// upgradesOff is the check's note of a host whose value turns the night's timer off. It names the
// value, and no timer's state: a guest or a fork may run its timer until its next setup.
const upgradesOff = "WS_NIGHTLY_UPGRADES_ENABLED is false: a setup turns the night's upgrades off on this host and in its guests"

func upgradesCheck(p enginecli.Env) *cobra.Command {
	return &cobra.Command{
		Use:   "check",
		Short: "fail where an upgrade or a reboot has waited three nights, or left a container down",
		Long: "It prints a line, with the nights and the reason, for each wait of the host and of each guest of the " +
			"list. It exits 1 where one is of three nights, where the probe for work has failed for three, and where " +
			"a container did not start after Docker's upgrade. A guest with no answer gets a note, as ws ubuntu host " +
			"guests check fails on it, and so does a false WS_NIGHTLY_UPGRADES_ENABLED, under which no wait fails.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			if p.Euid != 0 {
				return errors.New("run it as root")
			}
			v, err := values.ReadHost(p.Machine, hostVars)
			if err != nil {
				return err
			}
			waits, err := base.HostWaits(p.Machine)
			if err != nil {
				return err
			}
			var faults []fault.Fault
			var notes []string
			if !v.Base.NightlyUpgrades {
				notes = append(notes, upgradesOff)
			}
			// With the switch off no night's run ends a wait, so an old one is a note and no fault.
			now := time.Now()
			held := func(machine, short string, w base.Waits) {
				late, young := w.Overdue(machine, short, now)
				if !v.Base.NightlyUpgrades {
					late, young = nil, append(fault.Texts(late), young...)
				}
				faults, notes = append(faults, late...), append(notes, young...)
			}
			held("this host", "host", waits)
			list, err := p.Machine.ReadFile(docker.StoppedFile)
			if err != nil && !errors.Is(err, fs.ErrNotExist) {
				return err
			}
			faults = append(faults, leftDown("this host", "host", "host", list)...)
			for _, name := range v.Incus.GuestNames() {
				waits, list, err := guestNights(c.Context(), p.Machine, name)
				if err != nil {
					notes = append(notes, fmt.Sprintf("the guest %s: no read of its nights: %v", name, err))
					continue
				}
				held("the guest "+name, name, waits)
				faults = append(faults, leftDown("the guest "+name, name, "guest", list)...)
			}
			return report(c, p, "reboot", faults, notes, "upgrades: none has waited three nights")
		},
	}
}

// guestNights reads the guest's own files of its nights and of the containers that Docker's upgrade
// stopped. One that has run no night holds neither.
func guestNights(ctx context.Context, m effect.Machine, name string) (waits base.Waits, stopped []byte, err error) {
	read := func(path string) ([]byte, error) {
		return incus.Exec{M: m, Name: name}.Script(ctx, incus.Read, `test ! -e "$1" || cat "$1"`, path)
	}
	text, err := read(base.WaitsFile)
	if err != nil {
		return waits, nil, err
	}
	if waits, err = base.ParseWaits(text); err != nil {
		return waits, nil, err
	}
	stopped, err = read(docker.StoppedFile)
	return waits, stopped, err
}

// leftDown returns a fault where the text of a machine's docker.StoppedFile holds a container that did
// not start again. short is the machine in its subject.
func leftDown(machine, short, side string, text []byte) []fault.Fault {
	names := docker.LeftDown(text)
	if len(names) == 0 {
		return nil
	}
	return []fault.Fault{{Subject: short + ": containers down", Text: fmt.Sprintf("%s: Docker's upgrade left down %s: run ws ubuntu %s docker upgrade after there, which starts each or says why",
		machine, wire.Printable(strings.Join(names, ", ")), side)}}
}

// newGuestUpgradesCmd returns ws ubuntu guest upgrades.
func newGuestUpgradesCmd(p enginecli.Env, u effect.Units) *cobra.Command {
	return enginecli.Group("upgrades", "upgrade the guest at night, once nothing works there",
		upgradesRun(p, "upgrade an idle guest or fork",
			"Where ws ubuntu guest work finds nothing, it starts apt's daily upgrade, once a day. Where work runs, it "+
				"changes nothing and exits 0, and the next hour of ws-upgrade.timer tries again. It never reboots the guest, "+
				"which runs its host's kernel.",
			func() base.Night {
				return base.Night{M: p.Machine, U: u, Now: time.Now(),
					Probe: func(context.Context) work.Report { return work.Guest(p.Machine) }}
			}))
}

func upgradesRun(p enginecli.Env, short, long string, night func() base.Night) *cobra.Command {
	return &cobra.Command{
		Use: "run", Short: short, Long: long, Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			if p.Euid != 0 {
				return errors.New("run it as root")
			}
			lines, err := night().Run(c.Context())
			if err != nil {
				return err
			}
			_, err = fmt.Fprintln(c.OutOrStdout(), strings.Join(lines, "\n"))
			return err
		},
	}
}
