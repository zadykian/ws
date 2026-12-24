package cli

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/ubuntu/work"
)

// newHostWorkCmd returns ws ubuntu host work. socket is the host's own of the fork service.
func newHostWorkCmd(p enginecli.Env, socket string) *cobra.Command {
	return workCmd("list the work that runs on the host and in its guests and forks",
		"It names each claude, and what a login session or a Rex pane runs besides its shell. It names each command, "+
			"sem run and review round of the fork service too. "+workExit,
		func(ctx context.Context) work.Report { return work.Host(ctx, p.Machine, socket) })
}

// newGuestWorkCmd returns ws ubuntu guest work.
func newGuestWorkCmd(p enginecli.Env) *cobra.Command {
	return workCmd("list the work that runs in the guest, or in the fork",
		"It names each claude, each sem run, and what a login session or a Rex pane runs besides its shell. In a "+
			"fork it names each command of fork exec and fork run too. "+workExit,
		func(context.Context) work.Report { return work.Guest(p.Machine) })
}

// workExit ends each side's long help.
const workExit = "It leaves out what started it, and exits 1 where work runs or a read fails."

func workCmd(short, long string, probe func(context.Context) work.Report) *cobra.Command {
	return &cobra.Command{
		Use: "work", Short: short, Long: long, Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			return verdict(c.OutOrStdout(), workLines(probe(c.Context())), "no work runs")
		},
	}
}

// workLines returns a line for each piece of the report's work, and for a read that failed.
func workLines(r work.Report) []string {
	var lines []string
	for _, item := range r.Items {
		lines = append(lines, item.String())
	}
	if r.Err != nil {
		lines = append(lines, fmt.Sprintf("unknown, so it counts as work: %v", r.Err))
	}
	return lines
}
