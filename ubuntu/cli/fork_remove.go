package cli

import (
	"fmt"
	"strconv"

	"github.com/spf13/cobra"

	"github.com/zadykian/ws/ubuntu/roles/fork/client"
	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
)

func forkRemove(socket string) *cobra.Command {
	var req wire.RemoveRequest
	c := &cobra.Command{
		Use:   "remove NAME [--force] [--tree]",
		Short: "remove a fork below this guest, by its name or its label, where it holds no work",
		Long: "It refuses a fork whose repositories hold commits that no remote holds, or files changed since " +
			"its birth, and exits " + strconv.Itoa(wire.ExitGuarded) + ". A fork with forks of its own needs " +
			"--tree, and none goes where one holds work. The fork's volumes go with it, and nothing brings them back.",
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
