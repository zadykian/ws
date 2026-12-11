package cli

import (
	"errors"
	"fmt"
	"text/tabwriter"

	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/macos/roles/tailscale"
	"github.com/zadykian/ws/macos/values"
)

// newServersCmd returns ws macos servers, the group that lists and removes the Mac's servers.
func newServersCmd(p enginecli.Env, server *string) *cobra.Command {
	return enginecli.Group("servers", "list and remove the Mac's servers",
		newServersListCmd(p, server), newRemoveCmd(p, server))
}

// newServersListCmd returns ws macos servers list.
func newServersListCmd(p enginecli.Env, server *string) *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "list the Mac's servers with their target, slot and tailnet link",
		Long: "It lists each server of servers/: its target, its slot, and its link on the tailnet, which is " +
			"offline, direct or relayed. A server whose file ws refuses shows - and its errors " +
			"follow the list, with exit code 1. It reads alone, as the user, and takes no --server. On a VM it " +
			"reads no status and shows each server offline.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			if *server != "" {
				return errors.New("servers list lists every server: leave out --server")
			}
			dir := values.ServersDir(p.Getenv, p.Pwd)
			fleet := values.ReadFleet(p.Machine, dir)
			if fleet.NamesErr != nil {
				return fleet.NamesErr
			}
			if len(fleet.Servers) == 0 {
				return fmt.Errorf("no server in %s: write NAME/values.yml there, as macos/README.md says", dir)
			}
			var refused []error
			tailnet := tailscale.Read(c.Context(), p.Machine)
			w := tabwriter.NewWriter(c.OutOrStdout(), 0, 0, 2, ' ', 0)
			fmt.Fprintln(w, "NAME\tTARGET\tSLOT\tTAILNET") //nolint:errcheck // tabwriter buffers, and Flush returns the error
			for _, s := range fleet.Servers {
				target, slot := "-", "-"
				if s.Err != nil {
					refused = append(refused, s.Err)
				} else {
					target, slot = s.Conf.Target, fmt.Sprint(s.Conf.HostSlot())
				}
				fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", s.Name, target, slot, linkOf(tailnet, s.Name)) //nolint:errcheck // as above
			}
			return errors.Join(append(refused, w.Flush())...)
		},
	}
}

// linkOf is the link to the host's node, offline where the tailnet lists none.
func linkOf(s tailscale.Status, name string) tailscale.Link {
	n, _ := s.Host(name)
	return n.Link
}
