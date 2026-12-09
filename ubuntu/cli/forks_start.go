package cli

import (
	"errors"
	"slices"
	"strconv"

	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/ubuntu/roles/fork/client"
	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
)

// forksStart returns ws ubuntu host forks start, which reaches every fork by root's socket.
func forksStart(socket string) *cobra.Command {
	return &cobra.Command{
		Use:   "start NAME...",
		Short: "start forks of any guest, by their names, and wait for their boot",
		Long:  startLong,
		Args:  cobra.MinimumNArgs(1),
		RunE:  func(c *cobra.Command, args []string) error { return startForks(c, socket, args) },
	}
}

// forksStop returns ws ubuntu host forks stop, which reaches every fork by root's socket.
func forksStop(p enginecli.Env, socket string) *cobra.Command {
	var all, force bool
	c := &cobra.Command{
		Use:   "stop {NAME... | --all} [--force]",
		Short: "stop forks of any guest, by their names, or every fork that runs",
		Long: "Stops each fork named, or with --all each fork that runs, the deepest first, as before a " +
			"host's maintenance. A fork where a command of fork exec or fork run still runs is not stopped: " +
			"on a terminal ws asks first, and off one it goes on to the next fork, then fails with exit " + strconv.Itoa(wire.ExitRunning) +
			". --force stops it all the same.",
		Args: func(_ *cobra.Command, args []string) error {
			if all == (len(args) > 0) {
				return errors.New("name the forks to stop, or pass --all, and not both")
			}
			return nil
		},
		RunE: func(c *cobra.Command, args []string) error {
			if all {
				forks, err := client.List(c.Context(), socket)
				if err != nil {
					return forkExit(err)
				}
				for _, f := range slices.Backward(forks) {
					if f.State == "running" {
						args = append(args, f.Name)
					}
				}
			}
			return stopEach(c, p, socket, args, force, all)
		},
	}
	c.Flags().BoolVar(&all, "all", false, "stop every fork that runs")
	c.Flags().BoolVar(&force, "force", false, forceHelp)
	return c
}
