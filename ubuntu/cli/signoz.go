package cli

import (
	"errors"

	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/step"
	"github.com/zadykian/ws/ubuntu/roles/signoz"
	"github.com/zadykian/ws/ubuntu/values"
)

// newSignozCmd returns ws ubuntu host signoz: SigNoz's steps that no kind holds, which the signoz
// role's run units call.
func newSignozCmd(p enginecli.Env) *cobra.Command {
	password := signozSteps(p, "password", "write SigNoz's root password to "+signoz.Dir+"/root.env, once",
		"It draws the password where root.env is missing, and keeps the one there, whatever it holds, "+
			"with root's owner and mode 600.",
		func(m effect.Machine, _ effect.Out) ([]step.Step, error) {
			return []step.Step{signoz.Password(m)}, nil
		})
	sync := signozSteps(p, "sync", "set SigNoz's retention and dashboards through its API",
		"It waits for SigNoz's API at WS_SIGNOZ_URL, then sets the retention of WS_SIGNOZ_RETENTION_DAYS, "+
			"and creates or replaces each dashboard of WS_SIGNOZ_DASHBOARDS.",
		func(m effect.Machine, out effect.Out) ([]step.Step, error) {
			v, err := values.LoadHost(m, hostVars)
			return signoz.Sync(v.Signoz, m, out), err
		})
	volume := signozSteps(p, "volume", "make the ext4 image that holds ClickHouse's data, or grow it",
		"It makes the image of the smaller of WS_SIGNOZ_STORAGE_CAP_GIB and "+
			"WS_SIGNOZ_STORAGE_CAP_DISK_PERCENT of the root, whose blocks it takes at once, with an ext4 on "+
			"it. It grows a smaller image, online where it is mounted, and refuses a larger one: shrinking "+
			"is by hand, as the runbook says.",
		func(m effect.Machine, _ effect.Out) ([]step.Step, error) {
			v, err := values.LoadHost(m, hostVars)
			return signoz.Volume(v.Signoz, m), err
		})
	var capBytes int64
	trim := signozSteps(p, "trim", "drop the oldest days of telemetry while it passes its cap",
		"It reads the size of SigNoz's tables in ClickHouse and, while it passes the smaller of "+
			"WS_SIGNOZ_STORAGE_CAP_GIB and WS_SIGNOZ_STORAGE_CAP_DISK_PERCENT of the disk, drops "+
			"the oldest day from every table that holds one, never today's. It fails where today's data "+
			"alone passes the cap.",
		func(m effect.Machine, _ effect.Out) ([]step.Step, error) {
			v, err := values.LoadHost(m, hostVars)
			return signoz.Trim(v.Signoz, m, capBytes), err
		})
	trim.Flags().Int64Var(&capBytes, "cap-bytes", 0, "the cap in bytes, in place of the values' (for a trial)")
	return enginecli.Group("signoz", "SigNoz's steps that the signoz role's units run", password, volume, sync, trim)
}

// signozSteps returns a command of ws ubuntu host signoz that runs the steps that steps returns.
// --check plans them and applies none, and fails where one has a change to make: a run unit's
// check reads its exit status.
func signozSteps(p enginecli.Env, use, short, long string,
	steps func(m effect.Machine, out effect.Out) ([]step.Step, error),
) *cobra.Command {
	c := &cobra.Command{Use: use, Short: short, Long: long, Args: cobra.NoArgs}
	check := c.Flags().Bool("check", false, "plan the steps, apply none, and fail where one has a change to make")
	c.RunE = func(c *cobra.Command, _ []string) error {
		if p.Euid != 0 {
			return errors.New("run it as root")
		}
		term := effect.NewTerminal(c.ErrOrStderr())
		defer term.Flush()
		out := linesOf(term, c.CommandPath())
		s, err := steps(p.Machine, out)
		if err != nil {
			return err
		}
		changed, err := step.Run(c.Context(), s, out, *check)
		if err == nil && *check && changed {
			err = errors.New("changes are due")
		}
		return err
	}
	return c
}
