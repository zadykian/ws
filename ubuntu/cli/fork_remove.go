package cli

import (
	"fmt"
	"strconv"

	"github.com/spf13/cobra"

	"github.com/zadykian/ws/ubuntu/roles/fork/client"
	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
)

// forkRemove returns ws ubuntu guest fork remove.
func forkRemove(socket string) *cobra.Command {
	var req wire.RemoveRequest
	c := &cobra.Command{
		Use:   "remove NAME [--force] [--tree]",
		Short: "remove a fork below this guest, by its name or its label, where it holds no work",
		Long: "Removes the fork, with its volumes and its parts. The guard refuses a fork whose repositories " +
			"hold commits that no remote holds, or files changed since its birth, and names them: exit " + strconv.Itoa(wire.ExitGuarded) + ". " +
			"--force removes it all the same. A fork with forks of its own needs --tree, which removes them " +
			"too, the deepest first, and none where one holds work.",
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
	c.Flags().BoolVar(&req.Force, "force", false, "remove the fork whatever work it holds")
	c.Flags().BoolVar(&req.Tree, "tree", false, "remove the fork's own forks too, the deepest first")
	return c
}
