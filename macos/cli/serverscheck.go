package cli

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os/exec"
	"os/signal"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"github.com/zadykian/ws/engine"
	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/internal/sshcfg"
	"github.com/zadykian/ws/macos/roles/secrets"
	"github.com/zadykian/ws/macos/roles/tailscale"
	"github.com/zadykian/ws/macos/values"
)

const (
	// loginWait bounds each login, so that a host that hangs leaves the doctor's check, 40 s for every
	// login at once, time to report the rest.
	loginWait = 15 * time.Second
	// connectWait is ssh's ConnectTimeout, in seconds: a jump to main through its host waits on both.
	connectWait = "5"
	// serversChecked is servers check's line where every login answers.
	serversChecked = "ws servers: checked"
)

func newServersCheckCmd(p enginecli.Env, server *string) *cobra.Command {
	return &cobra.Command{
		Use:   "check",
		Short: "check that ssh logs in to each server's host by each path and to its guest main, with no prompt",
		Long: "It logs in by ssh with BatchMode to host.NAME by the tailnet and by its public address, and to NAME, " +
			"all at once and each within 15 s. It exits 1 where any login fails, and names each with its path and " +
			"ssh's last line; a host with no Tailscale node fails its tailnet path. A host whose key known_hosts " +
			"lacks gets one line and no login, as enroll records it; main's is trusted at a login by ssh NAME.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			if *server != "" {
				return errors.New("servers check takes no --server")
			}
			// A Ctrl-C reaches ws alone, as each login is a process group of its own: it ends them all.
			ctx, stop := signal.NotifyContext(c.Context(), syscall.SIGINT, syscall.SIGTERM)
			defer stop()
			dir := values.ServersDir(p.Getenv, p.Pwd)
			fleet := values.ReadFleet(p.Machine, dir)
			if fleet.NamesErr != nil {
				return fleet.NamesErr
			}
			if len(fleet.Servers) == 0 {
				return fmt.Errorf("no server in %s: add one by ws macos servers add NAME", dir)
			}
			home := p.Getenv("HOME")
			if home == "" {
				return errors.New("HOME is not set")
			}
			tailnet := tailscale.Read(ctx, p.Machine)
			problems := loginProblems(ctx, p.Machine, home, fleet.Servers, tailnet, loginWait)
			if ctx.Err() != nil {
				return errors.New("stopped before each login ended")
			}
			if len(problems) == 0 {
				_, err := fmt.Fprintln(c.OutOrStdout(), serversChecked)
				return err
			}
			if _, err := fmt.Fprintln(c.OutOrStdout(), strings.Join(problems, "\n")); err != nil {
				return err
			}
			return engine.ExitStatus{Code: 1}
		},
	}
}

// loginProblems logs in to each server's host by each path and to its main, all at once and each
// within wait. It returns a line for each that fails, in the fleet's order. A refused server gets one
// line and no login, as ssh's config holds none of its names, and so does one whose host's key home's
// known_hosts lacks. A host with no node fails its tailnet path.
func loginProblems(ctx context.Context, m effect.Machine, home string, servers []values.Server,
	tailnet tailscale.Status, wait time.Duration) []string {
	var lines []string
	var logins []sshLogin
	for _, s := range servers {
		if s.Err != nil {
			lines = append(lines, "fail "+s.Name+": "+strings.ReplaceAll(s.Err.Error(), "\n", "; "))
			continue
		}
		host := sshcfg.HostOf(s.Name)
		if err := provedHost(ctx, m, home, s.Name); err != nil {
			lines = append(lines, "fail "+host+": "+err.Error())
			continue
		}
		if n, ok := tailnet.Host(s.Name); ok {
			logins = append(logins, pathLogin(host, "the tailnet", n.Addr.String(), 22))
			lines = append(lines, "")
		} else {
			lines = append(lines, "fail "+host+" by the tailnet: the Tailscale app lists no node of "+s.Name)
		}
		port, _ := strconv.Atoi(s.Conf.PublicSSHPort)
		logins = append(logins, pathLogin(host, "the public address", s.Conf.PublicAddress, port),
			sshLogin{s.Name, loginArgs([]string{s.Name}, host)})
		lines = append(lines, "", "")
	}
	results := make([]string, len(logins))
	var wg sync.WaitGroup
	for i, l := range logins {
		wg.Go(func() { results[i] = login(ctx, m, l, wait) })
	}
	wg.Wait()
	var problems []string
	for _, l := range lines {
		if l == "" {
			l, results = results[0], results[1:]
		}
		if l != "" {
			problems = append(problems, l)
		}
	}
	return problems
}

// provedHost fails where home's known_hosts holds no key of the server name's host. Each login of its
// would end in ssh's "Host key verification failed.", which names no way on.
func provedHost(ctx context.Context, m effect.Machine, home, name string) error {
	key, err := secrets.HostKey(ctx, m, home, sshcfg.HostOf(name))
	if err == nil && key == "" {
		err = fmt.Errorf("%s holds no ed25519 key of it: run ws macos servers enroll --server %s",
			secrets.KnownHosts(home), name)
	}
	return err
}

// sshLogin is one login of the check: what its failed line names, and ssh's arguments.
type sshLogin struct {
	name string
	args []string
}

// pathLogin logs in to host, a server's host.NAME, by the path called path, at address and port.
// The -o options go ahead of ssh's config, which still sets HostKeyAlias host.NAME.
func pathLogin(host, path, address string, port int) sshLogin {
	at := net.JoinHostPort(address, strconv.Itoa(port))
	return sshLogin{fmt.Sprintf("%s by %s (%s)", host, path, at), loginArgs(sshTarget(host, address, port), "")}
}

// loginArgs are ssh's arguments to run true at target, the host and any -o ahead of it, with no
// prompt, through a non-empty jump. ssh passes no -o to a ProxyJump's own ssh, so the jump is a
// ProxyCommand that carries them.
func loginArgs(target []string, jump string) []string {
	opts := []string{"-o", "BatchMode=yes", "-o", "ConnectTimeout=" + connectWait}
	args := slices.Clone(opts)
	if jump != "" {
		args = append(args, "-o", "ProxyCommand=ssh "+strings.Join(opts, " ")+" -W '[%h]:%p' "+jump)
	}
	return append(append(args, target...), "true")
}

// login runs l by ssh within wait, whose end ends the ssh of l's jump too: that one waits on the
// key's agent past the login. It returns "" where the login passes, else its failed line.
func login(ctx context.Context, m effect.Machine, l sshLogin, wait time.Duration) string {
	ctx, cancel := context.WithTimeout(ctx, wait)
	defer cancel()
	_, err := m.RunGroup(ctx, "ssh", l.args...)
	switch {
	case err == nil:
		return ""
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		return fmt.Sprintf("fail %s: no answer within %s", l.name, wait)
	}
	reason := err.Error()
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		if last := lastLine(ee.Stderr); last != "" {
			reason = last
		}
	}
	return "fail " + l.name + ": " + reason
}

// lastLine is the last line of text that holds more than space, or "".
func lastLine(text []byte) string {
	lines := strings.Split(strings.TrimSpace(string(text)), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}
