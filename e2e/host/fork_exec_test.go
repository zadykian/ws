package host

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/internal/e2e"
)

// detachedBound bounds the wait for check 20's stop, which a fork refuses with exit 4 while it runs
// a command. The detached sleep keeps its scope for 10 seconds, and an exec of check 22 runs until
// its nc ends.
const detachedBound = 25 * time.Second

// forkExec holds the cases of exec, through fork and fork exec in main. The probes take the fork's
// name, which a lookup outside the cases gives.
func forkExec(t *testing.T) {
	dropping(t, "e1")
	ctx := t.Context()
	e2e.Must(t, "main holds the directory of the fork's command", ran(inMain("mkdir", "-p", "/root/e")...))
	e2e.Must(t, "a command of a new fork starts in its directory", func(ctx context.Context) error {
		r := booted(ctx, "incus", "exec", "-T", "main", "--", "/usr/local/bin/fork", "--label", "e1", "--dir", "/root/e", "--", "pwd")
		if err := e2e.Equal(r.Text(), "/root/e"); err != nil {
			// The shell's case read the output alone, so a failed command fails it by the output.
			return errors.Join(err, r.Exits(0))
		}
		return nil
	})
	name, err := labelled(ctx, "e1")
	e2e.Fatal(t, err)
	e2e.Must(t, "main lists the fork with its label", func(context.Context) error {
		if name == "" {
			return fmt.Errorf("main lists no fork of the label e1")
		}
		return nil
	})
	e2e.Check(t, "a command with no terminal keeps stdout and stderr apart", func(ctx context.Context) error {
		return apart(ctx, name)
	})
	e2e.Check(t, "a command on a terminal gets one", func(ctx context.Context) error { return onTerminal(ctx, name) })
	e2e.Check(t, "1 MiB passes through cat whole", func(ctx context.Context) error { return whole(ctx, name) })
	e2e.Check(t, "the exit code is the command's", func(ctx context.Context) error {
		return inFork(ctx, name, "sh", "-c", "exit 7").Exits(7)
	})
	e2e.Must(t, "a command leaves a file in the fork's /tmp", func(ctx context.Context) error {
		return inFork(ctx, name, "sh", "-c", "echo kept >/tmp/kept").Exits(0)
	})
	e2e.Must(t, "the fork stops", ran("incus", "stop", name))
	e2e.Must(t, "an exec starts a stopped fork", func(ctx context.Context) error { return started(ctx, name) })
	e2e.Check(t, "the file in the fork's /tmp outlived the stop", func(ctx context.Context) error {
		return printed(inFork(ctx, name, "cat", "/tmp/kept"), "kept")
	})
	e2e.Must(t, "a command that detaches a process returns", func(ctx context.Context) error {
		return detached(ctx, name)
	})
	e2e.Check(t, "the detached process keeps its scope", func(ctx context.Context) error { return scoped(ctx, name) })
	e2e.Check(t, "a ProxyCommand's nc reaches the fork's sshd", func(ctx context.Context) error {
		return banner(ctx, name)
	})
	forkSSH(t, name)
	e2e.Must(t, "20 a stop of "+name, func(ctx context.Context) error {
		return e2e.Poll(ctx, detachedBound, e2e.Step, ran(ws, "ubuntu", "host", "forks", "stop", name))
	})
	rows, err := forks(ctx)
	e2e.Fatal(t, err)
	e2e.Must(t, "fork --rm runs true", booting(inMain("/usr/local/bin/fork", "--rm", "--", "true")...))
	e2e.Check(t, "fork --rm leaves no fork", func(ctx context.Context) error { return mainLists(ctx, len(rows)) })
}

// forkExecArgs gives the arguments that run fork exec in main on the fork, with no terminal: its
// streams are the case's. The command fork is fork run, so fork exec goes through ws.
func forkExecArgs(fork string, args ...string) []string {
	return append([]string{"incus", "exec", "-T", "main", "--", ws, "ubuntu", "guest", "fork", "exec", fork, "--"}, args...)
}

// inFork runs fork exec in main on the fork, with boot's bound.
func inFork(ctx context.Context, fork string, args ...string) e2e.Result {
	return booted(ctx, forkExecArgs(fork, args...)...)
}

// apart holds where a command with no terminal writes o to stdout alone and e to stderr alone.
func apart(ctx context.Context, fork string) error {
	r := inFork(ctx, fork, "sh", "-c", "test ! -t 0 || exit 9; echo o; echo e >&2")
	if err := r.Exits(0); err != nil {
		return err
	}
	if err := e2e.Equal(r.Text(), "o"); err != nil {
		return fmt.Errorf("stdout: %w", err)
	}
	if err := e2e.Equal(strings.TrimRight(r.Stderr, "\n"), "e"); err != nil {
		return fmt.Errorf("stderr: %w", err)
	}
	return nil
}

// onTerminal holds where a command that main runs on a terminal gets one.
func onTerminal(ctx context.Context, fork string) error {
	r := booted(ctx, "incus", "exec", "-t", "main", "--", "script", "-qec", ws+" ubuntu guest fork exec "+fork+" -- tty", "/dev/null")
	if !strings.Contains(r.Stdout, "/dev/pts/") {
		return fmt.Errorf("got tty's %q, exit %d, want a /dev/pts/ path", r.Text(), r.Code)
	}
	return nil
}

// whole holds where 1 MiB passes through cat in the fork unchanged.
func whole(ctx context.Context, fork string) error {
	in := make([]byte, 1<<20)
	if _, err := rand.Read(in); err != nil {
		return err
	}
	r := e2e.Cmd{Args: forkExecArgs(fork, "cat"), Bound: boot, Stdin: bytes.NewReader(in)}.Run(ctx)
	if err := r.Exits(0); err != nil {
		return err
	}
	if r.Stdout != string(in) {
		return fmt.Errorf("got %d bytes back, other than the %d sent", len(r.Stdout), len(in))
	}
	return nil
}

// started holds where an exec runs in the stopped fork and leaves it running.
func started(ctx context.Context, fork string) error {
	if err := inFork(ctx, fork, "true").Exits(0); err != nil {
		return err
	}
	return prints(ctx, "RUNNING", "incus", "list", "^"+fork+"$", "--format", "csv", "--columns", "s")
}

// detached holds where a command that detaches a process returns within 10 seconds. Its sleep
// outlasts the scope's check right after it, and a command that waited for it would pass the bound.
func detached(ctx context.Context, fork string) error {
	r := e2e.Cmd{
		Args:  forkExecArgs(fork, "sh", "-c", "setsid sleep 10 </dev/null >/dev/null 2>&1 & echo ok"),
		Bound: 10 * time.Second,
	}.Run(ctx)
	return printed(r, "ok")
}

// scoped holds where the fork runs an active scope of ws-run.
func scoped(ctx context.Context, fork string) error {
	r := e2e.Run(ctx, "incus", "exec", fork, "--", "systemctl", "list-units", "--type=scope", "--state=active",
		"--plain", "--no-legend", "--no-pager", "ws-run-*")
	if err := r.Exits(0); err != nil {
		return err
	}
	if !strings.Contains(r.Stdout, "ws-run-") {
		return fmt.Errorf("got the active scopes %q, want one of ws-run", r.Text())
	}
	return nil
}

// banner holds where nc in the fork, as a ProxyCommand runs it, reads sshd's banner.
func banner(ctx context.Context, fork string) error {
	got := inFork(ctx, fork, "nc", "-w", "2", "127.0.0.1", "22").Stdout
	return e2e.Equal(got[:min(len(got), 4)], "SSH-")
}
