package cli

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/spf13/cobra"

	"github.com/zadykian/ws/engine"
	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/internal/sshcfg"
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
		Short: "check that ssh logs in to each server's host and its guest main, with no prompt",
		Long: "It logs in to host.NAME and NAME of each server by ssh with BatchMode, all at once, each within " +
			"15 s. It exits 1 where a login fails, and names each with ssh's last line; else it prints one line. " +
			"ssh refuses a key it does not know yet: log in once by ssh NAME to trust main's.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			if *server != "" {
				return errors.New("servers check takes no --server")
			}
			dir := values.ServersDir(p.Getenv, p.Pwd)
			fleet := values.ReadFleet(p.Machine, dir)
			if fleet.NamesErr != nil {
				return fleet.NamesErr
			}
			if len(fleet.Servers) == 0 {
				return fmt.Errorf("no server in %s: add one by ws macos servers add NAME", dir)
			}
			problems := loginProblems(c.Context(), p.Machine, fleet.Servers, loginWait)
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

// loginProblems logs in to each server's host and main at once, each within wait, and returns a
// line for each that fails, in the fleet's order. A refused server gets one line, as ssh's config
// holds none of its names.
func loginProblems(ctx context.Context, m effect.Machine, servers []values.Server, wait time.Duration) []string {
	type hop struct{ target, jump string }
	var lines []string
	var logins []hop
	for _, s := range servers {
		if s.Err != nil {
			lines = append(lines, "fail "+s.Name+": "+strings.ReplaceAll(s.Err.Error(), "\n", "; "))
			continue
		}
		logins = append(logins, hop{sshcfg.HostOf(s.Name), ""}, hop{s.Name, sshcfg.HostOf(s.Name)})
		lines = append(lines, "", "")
	}
	results := make([]string, len(logins))
	var wg sync.WaitGroup
	for i, h := range logins {
		wg.Go(func() { results[i] = login(ctx, m, h.target, h.jump, wait) })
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

// loginArgs are ssh's arguments to run true at target with no prompt, through a non-empty jump.
// ssh passes no -o to a ProxyJump's own ssh, so the jump is a ProxyCommand that carries them.
func loginArgs(target, jump string) []string {
	opts := []string{"-o", "BatchMode=yes", "-o", "ConnectTimeout=" + connectWait}
	args := slices.Clone(opts)
	if jump != "" {
		args = append(args, "-o", "ProxyCommand=ssh "+strings.Join(opts, " ")+" -W '[%h]:%p' "+jump)
	}
	return append(args, target, "true")
}

// login runs true at target by ssh with no prompt, through a non-empty jump, within wait. It returns
// "" where the login passes, else its failed line.
func login(ctx context.Context, m effect.Machine, target, jump string, wait time.Duration) string {
	ctx, cancel := context.WithTimeout(ctx, wait)
	defer cancel()
	_, err := m.Run(ctx, "ssh", loginArgs(target, jump)...)
	switch {
	case err == nil:
		return ""
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		return fmt.Sprintf("fail %s: no answer within %s", target, wait)
	}
	reason := err.Error()
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		if last := lastLine(ee.Stderr); last != "" {
			reason = last
		}
	}
	return "fail " + target + ": " + reason
}

// lastLine is the last line of text that holds more than space, or "".
func lastLine(text []byte) string {
	lines := strings.Split(strings.TrimSpace(string(text)), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}
