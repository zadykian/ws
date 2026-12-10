package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/zadykian/ws/ubuntu/roles/fork/client"
)

// forksPrune returns ws ubuntu host forks prune, which the daily timer ws-forks-prune runs.
func forksPrune(socket string) *cobra.Command {
	return &cobra.Command{
		Use:   "prune",
		Short: "remove the forks stopped past WS_FORKS keep that hold no work",
		Long: "Removes each fork that the service stopped longer than WS_FORKS keep ago, whose stop found it " +
			"clean and that holds no fork, and prints it. It starts no fork: one with work, or that ran " +
			"outside the service, stays, and a line names it and why. A stop checks before the shutdown, " +
			"and sees no later write.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			reply, err := client.Prune(c.Context(), socket)
			for _, name := range reply.Removed {
				_, _ = fmt.Fprintf(c.OutOrStdout(), "fork: removed %s\n", name)
			}
			for _, w := range reply.Kept {
				why := "it holds work"
				if w.Unchecked {
					why = "it is unchecked: " + w.Fault
				}
				_, _ = fmt.Fprintf(c.OutOrStdout(), "fork: kept %s past keep, as %s\n", w.Name, why)
			}
			if err != nil {
				return forkExit(err)
			}
			return nil
		},
	}
}
