package cli

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/netip"
	"os/signal"
	"syscall"

	sd "github.com/coreos/go-systemd/v22/daemon"
	"github.com/spf13/cobra"

	"github.com/zadykian/ws/engine"
	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/ubuntu/roles/fork/client"
	"github.com/zadykian/ws/ubuntu/roles/fork/daemon"
	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
	"github.com/zadykian/ws/ubuntu/values"
)

// newForksCmd returns ws ubuntu host forks: the fork role's commands on the host. socket is the
// host's own socket of the service, which list and reload ask, and listen opens a socket as serve
// does.
func newForksCmd(p enginecli.Env, socket string, listen daemon.ListenFunc) *cobra.Command {
	return enginecli.Group("forks", "the fork role's commands: the service that makes and keeps the guests' forks",
		forksServe(p, listen), forksList(socket), forksReload(p, socket))
}

// forksLimits returns the loader of the service's limits: WS_FORKS and WS_SEMAPHORES in the host's
// values, with the bridge and the listed guests' addresses, which no fork takes. It reads the file
// alone, as the guests' own files are no concern of the forks.
func forksLimits(p enginecli.Env) func(context.Context) (daemon.Limits, error) {
	return func(context.Context) (daemon.Limits, error) {
		data, err := p.Machine.ReadFile(hostVars)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return daemon.Limits{}, err
		}
		h, err := values.ParseHost(data)
		if err != nil {
			return daemon.Limits{}, fmt.Errorf("%s: %w", hostVars, err)
		}
		f := h.Forks
		l := daemon.Limits{Running: f.Running, Total: f.Total, Depth: f.Depth, Idle: f.Idle.Duration(), Keep: f.Keep.Duration(), Semaphores: h.Semaphores}
		if l.Bridge, err = netip.ParsePrefix(h.Incus.BridgeAddress); err != nil {
			return daemon.Limits{}, fmt.Errorf("%s: %w", hostVars, err)
		}
		for _, g := range h.Incus.Guests {
			addr, err := netip.ParseAddr(g.Address)
			if err != nil {
				return daemon.Limits{}, fmt.Errorf("%s: %w", hostVars, err)
			}
			l.Reserved = append(l.Reserved, addr)
		}
		return l, nil
	}
}

// forksServe returns ws ubuntu host forks serve, the service ws-forks.service runs.
func forksServe(p enginecli.Env, listen daemon.ListenFunc) *cobra.Command {
	return &cobra.Command{
		Use:   "serve",
		Short: "answer the guests' requests of forks, on the socket that each guest's directory holds",
		Long: "It listens by itself at " + daemon.RootSocket + " for the host's root, and at fork.sock in each " +
			"guest's directory, " + "which the guest's id alone passes, and it names a caller by that socket. It reads " +
			"the bounds of WS_FORKS, the counts of WS_SEMAPHORES and the instances of Incus at its start, and again at reload, until " +
			"SIGTERM. Its log goes to stderr, the journal's.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			svc := daemon.New(p.Machine, listen, forksLimits(p))
			stderr := c.ErrOrStderr()
			svc.Log = func(line string) { _, _ = fmt.Fprintln(stderr, line) }
			svc.Ready = func() { notifyReady(svc.Log) }
			ctx, stop := signal.NotifyContext(c.Context(), syscall.SIGTERM, syscall.SIGINT)
			defer stop()
			return svc.Run(ctx)
		},
	}
}

// notifyReady tells systemd that the service is up: its notify type holds a start, or a restart,
// until READY=1 comes, so the next unit finds the sockets there. It sends nothing where the unit
// names no NOTIFY_SOCKET.
func notifyReady(log func(string)) {
	if _, err := sd.SdNotify(false, sd.SdNotifyReady); err != nil {
		log(fmt.Sprintf("fork: systemd was not told that the service is ready: %v", err))
	}
}

// forksList returns ws ubuntu host forks list: every fork on the host.
func forksList(socket string) *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "list every fork of every guest: its name, parent, label, state and first directory",
		Long: "One line a fork, by depth and name, with a dash where a field is empty. The host's root sees each " +
			"fork, an orphan too, whose parent is gone, where a guest sees its own subtree.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			forks, err := client.List(c.Context(), socket)
			if err != nil {
				return forkExit(err)
			}
			return client.PrintList(c.OutOrStdout(), forks)
		},
	}
}

// forksReload returns ws ubuntu host forks reload, which the unit state/fork-sync runs.
func forksReload(p enginecli.Env, socket string) *cobra.Command {
	var check bool
	c := &cobra.Command{
		Use:   "reload",
		Short: "read WS_FORKS and WS_SEMAPHORES again, and listen for each guest that has a directory",
		Long: "It asks the running service to read WS_FORKS, WS_SEMAPHORES, the bridge and the guests' addresses again, and to listen at fork.sock in the directory " +
			"of each guest that holds an id and a directory. With --check it changes nothing, and exits 1 where " +
			"a guest has no listener, the service does not answer, or it holds other bounds or counts than the file's.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			reply, err := client.Reload(c.Context(), socket, check)
			if err != nil {
				return forkExit(err)
			}
			if check {
				return checkForks(p, reply)
			}
			l := reply.Limits
			_, _ = fmt.Fprintf(c.OutOrStdout(), "the fork service listens at %d sockets, and holds running %d, total %d, depth %d\n",
				len(reply.Listeners), l.Running, l.Total, l.Depth)
			return nil
		},
	}
	c.Flags().BoolVar(&check, "check", false, "change nothing, and exit 1 where a guest has no listener or the service differs from the file")
	return c
}

// checkForks fails where a guest has no listener, or the service holds other bounds or counts than
// WS_FORKS and WS_SEMAPHORES, or another bridge or guests' addresses than the file's.
func checkForks(p enginecli.Env, reply wire.ReloadReply) error {
	if len(reply.Missing) > 0 {
		return engine.ExitStatus{Code: 1, Err: fmt.Errorf("the fork service has no listener for %v", reply.Missing)}
	}
	want, err := forksLimits(p)(context.Background())
	if err != nil {
		return err
	}
	if got := reply.Limits; !got.Equal(want.Wire()) {
		return engine.ExitStatus{Code: 1, Err: fmt.Errorf("the fork service holds %+v, not %+v of %s", got, want, hostVars)}
	}
	return nil
}

// forkExit gives an error of a call the exit code that the service set.
func forkExit(err error) error {
	var e *client.Error
	if errors.As(err, &e) {
		return engine.ExitStatus{Code: e.ExitCode(), Err: err}
	}
	return err
}

// forkReload asks the host's fork service to read the guests' directories again, as guests remove
// does. A reply that lists a missing guest is no fault here.
func forkReload(ctx context.Context) error {
	_, err := client.Reload(ctx, daemon.RootSocket, false)
	return err
}
