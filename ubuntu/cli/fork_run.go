package cli

import (
	"context"
	"fmt"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/zadykian/ws/engine"
	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/ubuntu/roles/fork/client"
	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
)

// forkRun returns ws ubuntu guest fork run, which /usr/local/bin/fork runs.
func forkRun(p enginecli.Env, socket string) *cobra.Command {
	var label, dir string
	var remove bool
	c := &cobra.Command{
		Use:   "run [--name LABEL] [--dir DIR] [--rm] [-- CMD...]",
		Short: "run a command in a fork of this guest: the one that holds the label, or a new one",
		Long: "Makes a fork of this guest for the directory, or takes the one of its forks that holds the label, " +
			"starts it, and runs CMD there as root, in the directory: a login shell where CMD is missing. A " +
			"terminal on stdin and stdout gets one pseudo-terminal, else the three streams stay apart. TERM " +
			"alone of the env passes, and the exit code is CMD's. --rm removes the fork once CMD ends, with " +
			"no question.",
		Args: cobra.ArbitraryArgs,
		RunE: func(c *cobra.Command, args []string) error {
			at := dir
			if !filepath.IsAbs(at) {
				at = filepath.Join(p.Pwd, at)
			}
			e := execOf(c, p, wire.ExecRequest{Argv: args, Dir: at, Remove: remove})
			// A request too long for the service fails before Create, which would leave a new fork.
			if err := e.Check(); err != nil {
				return forkExit(err)
			}
			reply, err := client.Create(c.Context(), socket, label, at)
			if err != nil {
				return forkExit(err)
			}
			if reply.New {
				_, _ = fmt.Fprintf(c.ErrOrStderr(), "fork: made %s\n", reply.Fork.Name)
			}
			e.Request.Name = reply.Fork.Name
			return runExec(c, socket, e)
		},
	}
	c.Flags().SetInterspersed(false)
	c.Flags().StringVar(&label, "name", "", "the fork's label: the guest's fork that holds it runs CMD, or a new one takes it")
	c.Flags().StringVar(&dir, "dir", "", "the directory CMD starts in, recorded on the fork: this one where it is empty")
	c.Flags().BoolVar(&remove, "rm", false, "remove the fork once CMD ends, whatever it holds")
	return c
}

// forkExec returns ws ubuntu guest fork exec, which runs a command in any fork below the guest.
func forkExec(p enginecli.Env, socket string) *cobra.Command {
	c := &cobra.Command{
		Use:   "exec NAME [-- CMD...]",
		Short: "run a command in a fork below this guest, by its name or its label",
		Long: "Starts the fork where it is stopped, and runs CMD there as root, in root's home: a login shell " +
			"where CMD is missing. A terminal on stdin and stdout gets one pseudo-terminal, else the three " +
			"streams stay apart. TERM alone of the env passes, and the exit code is CMD's.",
		Args: cobra.MinimumNArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			// Flags end at NAME, so pflag keeps the -- that follows it as a word of CMD.
			argv := args[1:]
			if len(argv) > 0 && argv[0] == "--" {
				argv = argv[1:]
			}
			return runExec(c, socket, execOf(c, p, wire.ExecRequest{Name: args[0], Argv: argv}))
		},
	}
	c.Flags().SetInterspersed(false)
	return c
}

// execOf is the exec of req on the command's streams, with the env's TERM.
func execOf(c *cobra.Command, p enginecli.Env, req wire.ExecRequest) client.Exec {
	req.Term = p.Getenv("TERM")
	e := client.Exec{Request: req, Stdin: c.InOrStdin(), Stdout: c.OutOrStdout(), Stderr: c.ErrOrStderr()}
	// A pseudo-terminal merges stderr into stdout with CRLF line ends, so a redirected stdout gets
	// the three streams apart, as incus exec decides.
	if p.Console != nil && p.Console.IsTerminal() && enginecli.IsTerminal(c.OutOrStdout()) {
		e.Terminal = p.Console
	}
	return e
}

// runExec runs e at the service and exits with the command's code. A signal ends the command, and
// ws exits as it would.
func runExec(c *cobra.Command, socket string, e client.Exec) error {
	ctx, stop := enginecli.UntilSignal(c.Context())
	defer stop()
	exit, err := client.Run(ctx, socket, e)
	return commandExit(ctx, exit, err)
}

// commandExit is ws's exit for a command that ran past the service: the signal that ended ws, a
// fail's own code, or the command's. The command's code prints nothing of ws's own on stderr.
func commandExit(ctx context.Context, exit int, err error) error {
	cut, signaled := enginecli.SignalCause(ctx)
	switch {
	case signaled:
		return cut
	case err != nil:
		return forkExit(err)
	case exit != 0:
		return engine.ExitStatus{Code: exit}
	}
	return nil
}
