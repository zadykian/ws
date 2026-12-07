package cli

import (
	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/ubuntu/roles/fork/client"
)

// newForkCmd returns ws ubuntu guest fork: what a guest asks of the host's fork service, on the
// socket of its handle.
func newForkCmd(p enginecli.Env, socket string) *cobra.Command {
	return enginecli.Group("fork", "the forks of this guest, kept by the host's fork service", forkExec(p, socket), forkList(socket), forkRemove(socket), forkRun(p, socket),
		forkStart(socket), forkStop(p, socket))
}

// forkList returns ws ubuntu guest fork list.
func forkList(socket string) *cobra.Command {
	return listCmd(socket, "list this guest's forks and theirs: the name, parent, label, state and first directory",
		"One line a fork below this guest, by depth and name, with a dash where a field is empty. A fork "+
			"lists its own forks alone. A guest has a host, so a guest with no handle for it is a fault.")
}

// listCmd returns a list command that asks the service at socket for the forks it may see, and
// prints them. The guest's and the host's differ in their help alone.
func listCmd(socket, short, long string) *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: short,
		Long:  long,
		Args:  cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			forks, err := client.List(c.Context(), socket)
			if err != nil {
				return forkExit(err)
			}
			return client.PrintList(c.OutOrStdout(), forks)
		},
	}
}
