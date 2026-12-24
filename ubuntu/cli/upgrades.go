package cli

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/ubuntu/roles/base"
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

func upgradesCheck(p enginecli.Env) *cobra.Command {
	return &cobra.Command{
		Use:   "check",
		Short: "fail where an upgrade or a reboot has waited three nights",
		Long: "It prints a line, with the nights and the reason, for each wait of the host and of each guest of the " +
			"list. It exits 1 where one is of three nights, and where the probe for work has failed for three. A guest " +
			"that is down or gives no answer gets a note, as ws ubuntu host guests check fails on it.",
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
			now := time.Now()
			faults, notes := waits.Overdue("this host", now)
			for _, name := range v.Incus.GuestNames() {
				waits, err := guestWaits(c.Context(), p.Machine, name)
				if err != nil {
					notes = append(notes, fmt.Sprintf("the guest %s: no read of its nights: %v", name, err))
					continue
				}
				late, young := waits.Overdue("the guest "+name, now)
				faults, notes = append(faults, late...), append(notes, young...)
			}
			return report(c.OutOrStdout(), faults, notes, "upgrades: none has waited three nights")
		},
	}
}

// guestWaits reads the guest's own file of its nights. One that has run no night holds none.
func guestWaits(ctx context.Context, m effect.Machine, name string) (base.Waits, error) {
	text, err := incus.Exec{M: m, Name: name}.Script(ctx, incus.Read, `test ! -e "$1" || cat "$1"`, base.WaitsFile)
	if err != nil {
		return base.Waits{}, err
	}
	return base.ParseWaits(text)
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
