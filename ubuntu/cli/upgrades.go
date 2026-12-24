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
			}))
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
