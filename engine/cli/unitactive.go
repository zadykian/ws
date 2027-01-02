package cli

import (
	"errors"
	"fmt"
	"time"

	"github.com/spf13/cobra"

	"github.com/zadykian/ws/engine"
	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/kind"
)

func unitActive(p Env, ss sides) *cobra.Command {
	return &cobra.Command{
		Use:   "active",
		Short: "fail where a unit or a container that the specs keep running does not run as it should",
		Long: "It reads each systemd unit whose service runs \"running\" on this machine, a timer or a socket " +
			"included, and each service that a compose project keeps running. It names each unit that is not " +
			"active and each service that is stopped, unhealthy or restarted by Docker within 5 minutes, then " +
			"exits 1. It changes nothing, but its read starts a stopped Docker by docker.socket.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			s, err := ss.pick(p.Pwd)
			if err != nil {
				return err
			}
			if err := s.refuse(p); err != nil {
				return err
			}
			if s.Units == nil {
				return errors.New("this side has no service manager, so no unit of it runs")
			}
			r, err := loadUnits(c, p, s)
			defer r.term.Flush()
			if err != nil {
				return err
			}
			down, err := printInactive(c, s.Units, r.all)
			if err != nil {
				return err
			}
			faults, err := kind.ComposeFaults(c.Context(), r.all, time.Now())
			for _, fault := range faults {
				if _, err := fmt.Fprintln(c.OutOrStdout(), fault); err != nil {
					return err
				}
			}
			if err != nil {
				return err
			}
			if down || len(faults) > 0 {
				return engine.ExitStatus{Code: 1}
			}
			_, err = fmt.Fprintln(c.OutOrStdout(), "ws units: each unit and container that ws keeps running is well")
			return err
		},
	}
}

// printInactive prints a line for each systemd unit that units keep running and that is not active,
// and reports whether any is. Each line prints with its read, so that a later error drops none.
func printInactive(c *cobra.Command, u effect.Units, units []kind.Unit) (bool, error) {
	names, err := kind.RunningServices(c.Context(), units)
	if err != nil {
		return false, err
	}
	down := false
	for _, name := range names {
		st, err := u.State(c.Context(), name)
		if err != nil {
			return down, fmt.Errorf("reading %s: %w", name, err)
		}
		if st.Active {
			continue
		}
		down = true
		if _, err := fmt.Fprintln(c.OutOrStdout(), name+" is not active"); err != nil {
			return down, err
		}
	}
	return down, nil
}
