package cli

import (
	"context"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/cli/clitest"
	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// Both sides hold the hook's commands, and each side's apt file names them.
func TestDockerUpgradeRunsOnBothSides(t *testing.T) {
	t.Parallel()
	for side, group := range map[string]func(enginecli.Env, effect.Units) *cobra.Command{
		"host": newHostDockerCmd, "guest": newGuestDockerCmd,
	} {
		for _, step := range []string{"before", "after"} {
			e := clitest.Env()
			code, _, stderr := clitest.Run(e, []*cobra.Command{group(e, &effecttest.Units{})}, "VERSION 3\nA=1\n\n", "docker", "upgrade", step)
			if code == 0 || !strings.Contains(stderr, "run it as root") {
				t.Errorf("%s: %s as a user exits %d: %s", side, step, code, stderr)
			}
			e.Euid = 0
			code, stdout, stderr := clitest.Run(e, []*cobra.Command{group(e, &effecttest.Units{})}, "VERSION 3\nA=1\n\n", "docker", "upgrade", step)
			if code != 0 || stdout != "" {
				t.Errorf("%s: %s with nothing to do exits %d: %s%s", side, step, code, stdout, stderr)
			}
		}
	}
}

// signalled is a machine on which a signal reaches ws at its first docker command.
type signalled struct {
	*effecttest.Machine
	t *testing.T
}

func (s signalled) RunGroup(ctx context.Context, name string, args ...string) ([]byte, error) {
	if args[2] == "ps" && args[3] == "--quiet" {
		if err := syscall.Kill(syscall.Getpid(), syscall.SIGINT); err != nil {
			s.t.Error(err)
		}
		select {
		case <-ctx.Done():
		case <-time.After(5 * time.Second):
			s.t.Error("SIGINT did not reach the command")
		}
	}
	return s.Machine.RunGroup(ctx, name, args...)
}

// A Ctrl-C at apt's terminal reaches the hook too, and apt then starts nothing.
func TestDockerUpgradeStartsTheContainersAfterCtrlC(t *testing.T) { //nolint:paralleltest // it sends a signal to its own process
	const docker = "docker --host unix:///run/docker.sock "
	m := effecttest.NewMachine()
	m.Dirs["/var/lib/ws"] = 0o755
	m.Starts = map[string]effecttest.Result{
		docker + "ps ":                {Out: []byte("aaa\n")},
		docker + "container inspect ": {Out: []byte("false aaa /store\n")},
		docker + "stop aaa":           {},
		docker + "start aaa":          {},
	}
	e := clitest.Env()
	e.Machine, e.Euid = signalled{m, t}, 0
	u := &effecttest.Units{States: map[string]effect.UnitState{"docker.service": {Active: true}}}
	plan := "VERSION 3\nA=1\n\ndocker-ce 1 amd64 none < 2 amd64 none /a.deb\n"
	code, stdout, stderr := clitest.Run(e, []*cobra.Command{newHostDockerCmd(e, u)}, plan, "docker", "upgrade", "before")
	if want := "stopping for Docker's upgrade: store\nstarted again: store\n"; code != 130 || stdout != want || stderr != "" {
		t.Errorf("it exits %d and says %q, %q; want 130 and %q", code, stdout, stderr, want)
	}
}
