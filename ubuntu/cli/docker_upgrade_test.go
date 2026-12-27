package cli

import (
	"context"
	"os"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/pelletier/go-toml/v2"
	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/cli/clitest"
	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/ubuntu/roles/docker"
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

// The origin stands beside the hook that stops the containers, never without it. Docker's index has
// no Codename, so a pattern by codename would match nothing.
func TestDockerUpgradesAllowTheRepositoryBesideTheHook(t *testing.T) {
	t.Parallel()
	for _, side := range []string{"host", "guest"} {
		text, err := os.ReadFile(rolesDir + "/docker/mise." + side + ".toml") //nolint:gosec // a file of the tree, named by the test
		if err != nil {
			t.Fatal(err)
		}
		var c struct {
			Bootstrap struct {
				Files map[string]struct {
					Source string `toml:"source"`
				} `toml:"files"`
			} `toml:"bootstrap"`
		}
		if err := toml.Unmarshal(text, &c); err != nil {
			t.Fatal(err)
		}
		conf, err := os.ReadFile(rolesDir + "/docker/" + c.Bootstrap.Files["/etc/apt/apt.conf.d/52unattended-upgrades-docker"].Source)
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{
			"# Written by github.com/zadykian/ws, whose next run replaces any change made here.\n",
			"Unattended-Upgrade::Origins-Pattern {\n\t\"origin=Docker,label=Docker CE,suite=${distro_codename}\";\n};\n",
			"\nDPkg::Pre-Install-Pkgs { \"/usr/local/bin/ws ubuntu " + side + " docker upgrade before\"; };\n",
			"\nDPkg::Post-Invoke { \"/usr/local/bin/ws ubuntu " + side + " docker upgrade after\"; };\n",
			"\nDPkg::Tools::Options::/usr/local/bin/ws::Version \"3\";\n",
		} {
			if !strings.Contains(string(conf), want) {
				t.Errorf("the %s's file lacks %q:\n%s", side, want, conf)
			}
		}
	}
}

// A boot after a cut upgrade starts what the list holds, once Docker is up.
func TestDockerStartRunsAtBootWhereTheListStands(t *testing.T) {
	t.Parallel()
	for side, v := range sideValues(t) {
		m, u := dockerMachine(), &effecttest.Units{}
		e := kind.Env{M: m, U: u, Out: &effecttest.Out{}, Data: v, Side: side, Self: selfPath}
		if side == "host" {
			e.ToolsFiles = hostSide("").ToolsFiles
		}
		steps := loadSpecs(t, e)
		i := slices.IndexFunc(steps, func(k kind.Unit) bool { return k.Name == "service/docker-start" })
		if i < 0 {
			t.Fatalf("the %s holds no service/docker-start", side)
		}
		p, err := steps[i].Step.Plan(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		if err := steps[i].Step.Apply(t.Context(), p); err != nil {
			t.Fatal(err)
		}
		if calls := strings.Join(u.Calls, "\n"); !strings.Contains(calls, "enable ws-docker-start.service") || strings.Contains(calls, "\nstart") {
			t.Errorf("the %s's calls are %q, want the unit enabled and not started", side, u.Calls)
		}
		got := string(m.Files["/etc/systemd/system/ws-docker-start.service"])
		for _, want := range []string{
			"\nAfter=docker.service\n", "\nConditionPathExists=" + docker.StoppedFile + "\n",
			"\nExecStart=/usr/local/bin/ws ubuntu " + side + " docker upgrade after\n",
			"\nWantedBy=multi-user.target\n",
		} {
			if !strings.Contains(got, want) {
				t.Errorf("the %s's unit lacks %q:\n%s", side, want, got)
			}
		}
	}
}
