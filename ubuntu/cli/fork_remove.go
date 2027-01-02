package cli

import (
	"fmt"
	"strconv"

	"github.com/spf13/cobra"

	"github.com/zadykian/ws/ubuntu/roles/fork/client"
	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
)

// forkRemove returns ws ubuntu guest fork remove, which reaches the forks below its caller.
func forkRemove(socket string) *cobra.Command {
	return removeCmd(socket, "remove a fork below this guest, by its name or its label, where it runs no command and holds no work")
}

// forksRemove returns ws ubuntu host forks remove, which reaches every fork by root's socket, an
// orphan too. The service resolves no label for root, as labels are unique among one parent's forks alone.
func forksRemove(socket string) *cobra.Command {
	return removeCmd(socket, "remove a fork of any guest, by its name, where it runs no command and holds no work")
}

// removeCmd returns a remove command that asks the service at socket. The guest's and the host's
// differ in their short help alone.
func removeCmd(socket, short string) *cobra.Command {
	var req wire.RemoveRequest
	c := &cobra.Command{
		Use:   "remove NAME [--force] [--tree]",
		Short: short,
		Long: "It refuses a fork that runs a command, with exit " + strconv.Itoa(wire.ExitRunning) + ", and one with " +
			"commits that no remote holds, or files changed since its birth, with exit " + strconv.Itoa(wire.ExitGuarded) + ". " +
			"A fork with forks of its own needs --tree, and none goes where one is refused. The fork's volumes go " +
			"with it, and nothing brings them back.",
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			req.Name = args[0]
			reply, err := client.Remove(c.Context(), socket, req)
			if err != nil {
				return forkExit(err)
			}
			for _, name := range reply.Forks {
				_, _ = fmt.Fprintf(c.OutOrStdout(), "fork: removed %s\n", name)
			}
			return nil
		},
	}
	c.Flags().BoolVar(&req.Force, "force", false, "remove the fork whatever it runs and holds")
	c.Flags().BoolVar(&req.Tree, "tree", false, "remove the fork's own forks too, the deepest first")
	return c
}
