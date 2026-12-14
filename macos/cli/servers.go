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

func newServersCmd(p enginecli.Env, server *string) *cobra.Command {
	return enginecli.Group("servers", "add, check, enroll, list and remove the Mac's servers",
		newAddCmd(p, server), newServersCheckCmd(p, server), newServersEnrollCmd(p, server), newServersListCmd(p, server),
		newRemoveCmd(p, server))
}

func newServersListCmd(p enginecli.Env, server *string) *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "list the Mac's servers with their target, slot, tailnet link and names",
		Long: "NAMES is the address that the Mac's resolver gives NAME.internal, by the tailnet's split DNS, or " +
			"none where it gives none. A server whose file ws refuses shows -, its errors follow the list, and " +
			"list exits 1. On a VM it reads no status, and shows each server offline, with no names.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			if *server != "" {
				return errors.New("servers list takes no --server")
			}
			dir := values.ServersDir(p.Getenv, p.Pwd)
			fleet := values.ReadFleet(p.Machine, dir)
			if fleet.NamesErr != nil {
				return fleet.NamesErr
			}
			if len(fleet.Servers) == 0 {
				return fmt.Errorf("no server in %s: add one by ws macos servers add NAME", dir)
			}
			var refused []error
			tailnet := tailscale.Read(c.Context(), p.Machine)
			w := tabwriter.NewWriter(c.OutOrStdout(), 0, 0, 2, ' ', 0)
			fmt.Fprintln(w, "NAME\tTARGET\tSLOT\tTAILNET\tNAMES") //nolint:errcheck // tabwriter buffers, and Flush returns the error
			for _, s := range fleet.Servers {
				target, slot := "-", "-"
				if s.Err != nil {
					refused = append(refused, s.Err)
				} else {
					target, slot = s.Conf.Target, fmt.Sprint(s.Conf.HostSlot())
				}
				fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\n", s.Name, target, slot, linkOf(tailnet, s.Name), //nolint:errcheck // as above
					tailscale.Lookup(c.Context(), p.Machine, s.Name))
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
