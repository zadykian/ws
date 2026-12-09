package cli

import (
	"bufio"
	"cmp"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/zadykian/ws/engine"
	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/ubuntu/roles/fork/client"
	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
)

// startLong is the help of both start commands, which share startForks.
const startLong = "Starts each fork that is stopped, within WS_FORKS running, and returns once its boot and " +
	"cloud-init are over. A fork that runs is left alone. A fork that fails does not hold back the rest, and ws " +
	"fails at the end, naming each."

// forceHelp is the help of --force on both stop commands, which share stopForks.
const forceHelp = "stop the forks whatever commands run there"

// forkStart returns ws ubuntu guest fork start.
func forkStart(socket string) *cobra.Command {
	return &cobra.Command{
		Use:   "start NAME...",
		Short: "start forks below this guest, by their names or their labels, and wait for their boot",
		Long:  startLong,
		Args:  cobra.MinimumNArgs(1),
		RunE:  func(c *cobra.Command, args []string) error { return startForks(c, socket, args) },
	}
}

// forkStop returns ws ubuntu guest fork stop.
func forkStop(p enginecli.Env, socket string) *cobra.Command {
	var force bool
	c := &cobra.Command{
		Use:   "stop NAME... [--force]",
		Short: "stop forks below this guest, by their names or their labels",
		Long: "Stops each fork that runs. A fork where a command of fork exec or fork run still runs, a " +
			"detached one too, is not stopped: on a terminal ws asks first, and off one it goes on to the next fork, then fails with exit " + strconv.Itoa(wire.ExitRunning) + ". " +
			"--force stops it all the same, which ends its commands.",
		Args: cobra.MinimumNArgs(1),
		RunE: func(c *cobra.Command, args []string) error { return stopForks(c, p, socket, args, force) },
	}
	c.Flags().BoolVar(&force, "force", false, forceHelp)
	return c
}

// startForks starts each fork in turn, and prints it. It goes on past a failure, as stopEach does,
// so that one fork does not hold back the rest, and fails at the end, naming each.
func startForks(c *cobra.Command, socket string, names []string) error {
	var failed []error
	for _, name := range names {
		entry, err := client.Start(c.Context(), socket, name, c.ErrOrStderr())
		if err != nil {
			failed = append(failed, err)
			continue
		}
		_, _ = fmt.Fprintf(c.OutOrStdout(), "fork: %s runs\n", entry.Name)
	}
	if len(failed) == 0 {
		return nil
	}
	return forkExit(errors.Join(failed...))
}

// stopForks stops each fork named, as stopEach does with no list.
func stopForks(c *cobra.Command, p enginecli.Env, socket string, names []string, force bool) error {
	return stopEach(c, p, socket, names, force, false)
}

// stopEach stops each fork in turn, and prints it. Where a command still runs in one, it asks on a
// terminal before it stops the fork all the same. Off one it goes on past the fork, as an agent has
// no terminal, and past any other failure too. It fails once at the end, naming each failure: with
// wire.ExitRunning where each was a refusal, else with the first other one's code. A fork of a list that went
// since counts as stopped, as a sweep or a removal may take it meanwhile.
func stopEach(c *cobra.Command, p enginecli.Env, socket string, names []string, force, listed bool) error {
	in := bufio.NewReader(c.InOrStdin())
	var failed []error
	var other error
	for _, name := range names {
		entry, err := client.Stop(c.Context(), socket, wire.StopRequest{Name: name, Force: force})
		var e *client.Error
		if errors.As(err, &e) && e.Fail.Exit == wire.ExitRunning {
			if p.Console == nil || !p.Console.IsTerminal() {
				failed = append(failed, err)
				continue
			}
			_, _ = fmt.Fprintf(c.ErrOrStderr(), "%s. Stop it all the same? (yes/no) [no]: ", e.Fail.Message)
			if answer, _ := in.ReadString('\n'); strings.TrimSpace(answer) != "yes" {
				failed = append(failed, fmt.Errorf("not confirmed, so %s runs on", name))
				continue
			}
			entry, err = client.Stop(c.Context(), socket, wire.StopRequest{Name: name, Force: true})
		}
		switch {
		case err == nil:
			_, _ = fmt.Fprintf(c.OutOrStdout(), "fork: %s is stopped\n", entry.Name)
		case !listed || !goneFork(err):
			failed = append(failed, err)
			other = cmp.Or(other, err)
		}
	}
	var e *client.Error
	switch {
	case errors.As(other, &e):
		return engine.ExitStatus{Code: e.ExitCode(), Err: errors.Join(failed...)}
	case other != nil:
		return errors.Join(failed...)
	case len(failed) > 0:
		return engine.ExitStatus{Code: wire.ExitRunning, Err: fmt.Errorf("%w: --force stops them all the same", errors.Join(failed...))}
	}
	return nil
}
