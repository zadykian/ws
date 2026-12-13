package cli

import (
	"errors"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/zadykian/ws/engine"
	"github.com/zadykian/ws/engine/core/kind"
)

func unitActive(p Env, ss sides) *cobra.Command {
	return &cobra.Command{
		Use:   "active",
		Short: "fail where a unit that a service of the specs keeps running is not active",
		Long: "It reads each systemd unit whose service runs \"running\" on this machine, a timer or a socket " +
			"included. It prints a line for each that is not active, then exits 1, and changes nothing.",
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
			names, err := kind.RunningServices(c.Context(), r.all)
			if err != nil {
				return err
			}
			var down []string
			for _, name := range names {
				st, err := s.Units.State(c.Context(), name)
				if err != nil {
					return fmt.Errorf("reading %s: %w", name, err)
				}
				if !st.Active {
					down = append(down, name+" is not active")
				}
			}
			if len(down) == 0 {
				_, err = fmt.Fprintln(c.OutOrStdout(), "ws units: each running unit is active")
				return err
			}
			if _, err := fmt.Fprintln(c.OutOrStdout(), strings.Join(down, "\n")); err != nil {
				return err
			}
			return engine.ExitStatus{Code: 1}
		},
	}
}
