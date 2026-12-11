package cli

import (
	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/ubuntu/roles/cable"
	"github.com/zadykian/ws/ubuntu/values"
)

func newCableCmd(p enginecli.Env, u effect.Units) *cobra.Command {
	return enginecli.Group("cable", "the cable role's check and reload, which its units run", newCableCheckCmd(p, u),
		newCableReloadCmd(p, u))
}

func newCableCheckCmd(p enginecli.Env, u effect.Units) *cobra.Command {
	return &cobra.Command{
		Use:   "check [FILE]",
		Short: "refuse a cable's port that is an uplink, and a netplan FILE that would not set it up alone",
		Long: "With no WS_CABLE_INTERFACE it passes, as there is no cable. It fails where the port is missing, " +
			"carries a default route or holds a DHCP lease, or where networkd does not run. With FILE, the " +
			"cable's new netplan file, it fails too where netplan refuses it with the others or would hand the port " +
			"to another entry.",
		Args: cobra.MaximumNArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			v, err := values.LoadHost(p.Machine, hostVars)
			if err != nil {
				return err
			}
			file := ""
			if len(args) == 1 {
				file = args[0]
			}
			return cable.Check(c.Context(), p.Machine, u, v.Cable, file)
		},
	}
}

func newCableReloadCmd(p enginecli.Env, u effect.Units) *cobra.Command {
	c := &cobra.Command{
		Use:   "reload",
		Short: "put netplan's files in force where the cable's file changed since the last reload",
		Long: "It reloads netplan where the cable's file changed since the last reload, as where the file is new " +
			"or gone. Another netplan file's change never makes it due, and a failed reload stays due. Before a " +
			"reload it checks the cable's file as cable check FILE does, so that no other file takes the port.",
		Args: cobra.NoArgs,
	}
	check := c.Flags().Bool("check", false, "fail where a reload is due, and change nothing")
	c.RunE = func(c *cobra.Command, _ []string) error {
		v, err := values.LoadHost(p.Machine, hostVars)
		if err != nil {
			return err
		}
		term := effect.NewTerminal(c.ErrOrStderr())
		defer term.Flush()
		return settle(c.Context(), linesOf(term, c.CommandPath()),
			[]resource.Resource{cable.Reload{M: p.Machine, U: u, Cable: v.Cable}}, *check)
	}
	return c
}
