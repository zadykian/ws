package cli

import (
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/ubuntu/roles/fork/client"
	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
)

// newSemCmd returns ws ubuntu guest sem: the host-wide semaphores, which the host's fork service
// holds on the socket of the guest's handle.
func newSemCmd(p enginecli.Env, socket string) *cobra.Command {
	return enginecli.Group("sem", "the host's semaphores, which bound the heaviest tasks of every guest and fork", semList(socket), semRun(p, socket))
}

// semRun returns ws ubuntu guest sem run.
func semRun(p enginecli.Env, socket string) *cobra.Command {
	return &cobra.Command{
		Use:   "run NAME -- CMD...",
		Short: "run a command while it holds a slot of a semaphore of the host's WS_SEMAPHORES",
		Long: "Waits in line for a slot of NAME, first come first served, then runs CMD here with ws's " +
			"streams, and exits with CMD's code. The slot is held while ws runs, and freed as it exits, " +
			"crashes or is killed. A name that WS_SEMAPHORES lacks exits " + strconv.Itoa(wire.ExitSoftware) + ", and a missing handle or a " +
			"service that does not answer fails: CMD runs in neither case. A command that holds NAME " +
			"and asks for it again waits on itself.",
		Args: func(c *cobra.Command, args []string) error {
			if c.ArgsLenAtDash() != 1 || len(args) < 2 {
				return errors.New("it takes NAME, then -- and the command")
			}
			return nil
		},
		RunE: func(c *cobra.Command, args []string) error {
			streams, ok := p.Machine.(effect.Streams)
			if !ok {
				return errors.New("this machine streams no command")
			}
			ctx, running, stop := enginecli.UntilSignalInGroup(c.Context())
			defer stop()
			spec := effect.StreamSpec{Stdin: c.InOrStdin(), Stdout: c.OutOrStdout(), Stderr: c.ErrOrStderr()}
			if term := p.Getenv("TERM"); term != "" {
				spec.Env = []string{"TERM=" + term}
			}
			exit, err := client.Hold(ctx, socket, args[0], c.ErrOrStderr(), func() (int, error) {
				running()
				return streams.Stream(ctx, spec, args[1], args[2:]...)
			})
			return commandExit(ctx, exit, err)
		},
	}
}

// semList returns ws ubuntu guest sem list.
func semList(socket string) *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "list each semaphore of the host: its count, holders and waiters",
		Long: "One line a semaphore of WS_SEMAPHORES, by name, under a header. The semaphores are the host's, " +
			"so the list names the holders and waiters of every guest and fork, each with how long it " +
			"held or waited.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			sems, err := client.SemList(c.Context(), socket)
			if err != nil {
				return forkExit(err)
			}
			if err := client.PrintSems(c.OutOrStdout(), sems, time.Now()); err != nil {
				return fmt.Errorf("print the semaphores: %w", err)
			}
			return nil
		},
	}
}
