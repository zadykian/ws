package cli

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"syscall"

	"github.com/spf13/cobra"

	"github.com/zadykian/ws/engine"
	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/ubuntu/roles/fork/client"
	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
)

func forkRun(p enginecli.Env, socket string) *cobra.Command {
	var label, dir string
	var remove bool
	c := &cobra.Command{
		Use:   "run [--label LABEL | --rm] [--dir DIR] [-- CMD...]",
		Short: "run a command in a fork of this guest: the one that holds the label, or a new one",
		Long: "It runs CMD as root in the directory, in the guest's fork that holds the label, or else in a new " +
			"one; a login shell runs without CMD. Only TERM passes of the env, and the exit code is CMD's, or 141 " +
			"where a stdout with no reader ends CMD. --rm is for a new fork with no label: it removes the fork " +
			"once CMD ends, with no question, whatever it holds.",
		Args: cobra.ArbitraryArgs,
		RunE: func(c *cobra.Command, args []string) error {
			// The label may find a fork that another session made, whose work --rm would delete. cobra's
			// MarkFlagsMutuallyExclusive would exit 1, with no line on the help.
			if remove && label != "" {
				return engine.UsageError{Err: errors.New("--rm takes no --label: a fork with a label stays, so remove it by ws ubuntu guest fork remove")}
			}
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
	c.Flags().StringVar(&label, "label", "", "the label of the fork that runs CMD")
	c.Flags().StringVar(&dir, "dir", "", "the directory CMD starts in, the current one by default, which fork list shows for a new fork")
	c.Flags().BoolVar(&remove, "rm", false, "remove the new fork once CMD ends, whatever it holds")
	return c
}

func forkExec(p enginecli.Env, socket string) *cobra.Command {
	c := &cobra.Command{
		Use:   "exec NAME [-- CMD...]",
		Short: "run a command in a fork below this guest, by its name or its label",
		Long: "It starts the fork where stopped, and runs CMD as root in root's home, or a login shell " +
			"without CMD. Only TERM passes of the env, and the exit code is CMD's, or 141 where a stdout with no " +
			"reader ends CMD, as at an ssh's end.",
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
	if p.Console.IsTerminal() && enginecli.IsTerminal(c.OutOrStdout()) {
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
// fail's own code, or the command's. The command's code prints nothing of ws's own on stderr. A
// caller that left exits as a write to its pipe would, and gets no line, as nobody reads it.
func commandExit(ctx context.Context, exit int, err error) error {
	cut, signaled := enginecli.SignalCause(ctx)
	switch {
	case signaled:
		return cut
	case errors.Is(err, client.ErrCallerGone):
		return engine.SignalExit{Sig: syscall.SIGPIPE}
	case err != nil:
		return forkExit(err)
	case exit != 0:
		return engine.ExitStatus{Code: exit}
	}
	return nil
}
