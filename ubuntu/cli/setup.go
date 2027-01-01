package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"strings"
	"syscall"

	"github.com/spf13/cobra"

	"github.com/zadykian/ws/engine"
	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/engine/core/resource/fetch"
	"github.com/zadykian/ws/internal/agekey"
	"github.com/zadykian/ws/internal/setup"
	"github.com/zadykian/ws/ubuntu/roles/fork/daemon"
)

// setupSide is what a side's setup differs in: its name, its values, whether it runs in a container
// alone, and whether it keeps the secrets or dotfiles. A host keeps its guests' secrets: it alone
// runs the secrets task, asks for work before a new ws, and ends by its secrets key's recipient.
type setupSide struct {
	name       string
	values     valuesSide
	container  bool
	secretsKey bool
	// dotfiles has the plan ask mise's status, as mise's plan leaves a [dotfiles] entry out.
	dotfiles bool
}

var (
	guestSetup = setupSide{name: "guest", values: guestValues, container: true, dotfiles: true}
	hostSetup  = setupSide{name: "host", values: hostValues, secretsKey: true}
)

// env returns the env of the side's miserc, its name. A guest runs under a host, which runs its
// SigNoz, so setup refuses a guest's on a machine outside a container.
func (s setupSide) env(m effect.Machine) (string, error) {
	if s.container && !kind.InContainer(m) {
		return "", errors.New("this machine is no container, and a guest runs in one: " +
			"run ws ubuntu host setup to set it up as a host")
	}
	return s.name, nil
}

// dir is where mise's bootstrap runs: the side's roles, in the tree.
func (s setupSide) dir() string { return path.Join(setup.TreeDir, "ubuntu", s.name) }

// cloneDir is the host's clone of ws's secrets, which the task secrets makes on its first run.
const cloneDir = "/var/lib/ws/secrets"

// setupConfig is what ws ubuntu SIDE setup takes from the build, which the tests replace.
type setupConfig struct {
	// Mise is the release of mise that setup installs.
	Mise setup.MiseRelease
	// Tree is the release's tree that the build embeds, as git's tar.gz.
	Tree []byte
	// Enter readies the process. It sets umask 022, so that what the run makes stays root's alone
	// for the guard of the next run. It changes to /, as mise loads the config of the directory it runs
	// in, and a checkout there is not the tree. Nil does neither.
	Enter func() error
	// Forks is the host's own socket of the fork service, which a host's setup asks for work.
	Forks string
}

// liveSetup is the config of a run on the machine.
func liveSetup() setupConfig {
	return setupConfig{Mise: setup.PinnedMise, Tree: setup.Embedded(), Forks: daemon.RootSocket, Enter: func() error {
		syscall.Umask(0o022)
		return os.Chdir("/")
	}}
}

// newSetupCmd returns ws ubuntu SIDE setup, which sets the server up as root by mise's bootstrap,
// from the tree of this ws's release.
func newSetupCmd(p enginecli.Env, cfg setupConfig, side setupSide) *cobra.Command {
	c := &cobra.Command{
		Use:   "setup",
		Short: "set the " + side.name + " up, as root",
		Long: "Run it by the ws that ws update installed: another version is refused, and a build that names " +
			"no release needs --in-place. A second run changes nothing" + hostHelp(side),
		Args: cobra.NoArgs,
	}
	inPlace := c.Flags().Bool("in-place", false, "run the tree in "+setup.TreeDir+" as it stands, after the guard")
	plan := c.Flags().Bool("plan", false, planFlag(side))
	secrets, cutWork := new(bool), new(bool)
	if side.secretsKey {
		cutWork = enginecli.CutWork(c)
		secrets = c.Flags().Bool("secrets", false, "run the task secrets, which clones them, as setup does once they stand, "+
			"after the plain bootstrap where the task's inputs are missing")
	}
	c.RunE = func(c *cobra.Command, _ []string) error {
		if p.Euid != 0 {
			return errors.New("run it as root")
		}
		if err := ubuntu(p.Machine); err != nil {
			return err
		}
		tag := ""
		if !*inPlace {
			var err error
			if tag, err = setup.ReleaseTag(p.Version); err != nil {
				return err
			}
		}
		if cfg.Enter != nil {
			if err := cfg.Enter(); err != nil {
				return err
			}
		}
		if err := setup.CheckInstalled(c.Context(), p.Machine, p.Version); err != nil {
			return err
		}
		if err := checkValues(p.Machine, side.values); err != nil {
			return err
		}
		env, err := side.env(p.Machine)
		if err != nil {
			return err
		}
		steps, err := setupSteps(c.Context(), p.Machine, cfg, env, tag)
		if err != nil {
			return err
		}
		term := effect.NewTerminal(c.ErrOrStderr())
		defer term.Flush()
		out := linesOf(term, c.CommandPath())
		if *plan {
			return planSetup(c.Context(), p.Machine, out, side, steps, *secrets)
		}
		if side.secretsKey && !*cutWork {
			m := p.Machine
			if err := hostBusy(c.Context(), m, treeGuard(m, tag), treeOf(m, cfg, tag), cfg.Forks); err != nil {
				return err
			}
		}
		if err := settle(c.Context(), out, steps, false); err != nil {
			return err
		}
		if err := runBootstrap(c.Context(), p.Machine, side, *secrets, nil); err != nil {
			return err
		}
		if side.secretsKey {
			return printSecretsKey(p.Machine, c.OutOrStdout())
		}
		return nil
	}
	return c
}

// hostHelp is the help that a host's setup adds: when it asks for work, and the line it ends by.
func hostHelp(side setupSide) string {
	if !side.secretsKey {
		return "."
	}
	return ", and one that brings a new ws or replaces the tree refuses while work runs on the host, in a guest or " +
		"in a fork. Its last line is the secrets key's recipient and fingerprint, which ws macos secrets add HOST " +
		"shows to compare."
}

// planFlag is the line of --plan. A host's plan runs the task, which fetches the secrets' clone.
func planFlag(side setupSide) string {
	if side.secretsKey {
		return "plan the steps: exit 2 where a change is due, and change nothing but the secrets' clone"
	}
	return "plan the steps: exit 2 where a change is due, and change nothing"
}

// printSecretsKey prints the secrets key's recipient and its fingerprint. The bootstrap made the
// file, so a run that ended well and finds none, or another form, fails.
func printSecretsKey(m effect.Machine, w io.Writer) error {
	text, err := m.ReadFile(agekey.SecretsKeyPub)
	if err != nil {
		return fmt.Errorf("the secrets key's recipient: %w", err)
	}
	r := strings.TrimSuffix(string(text), "\n")
	if !agekey.Recipient.MatchString(r) {
		return fmt.Errorf("%s holds no age recipient: run ws ubuntu host secrets-key make", agekey.SecretsKeyPub)
	}
	_, err = fmt.Fprintf(w, "secrets key: %s %s\n", r, agekey.Fingerprint(r))
	return err
}

// runBootstrap runs mise's bootstrap, the task secrets, or both, as bootstraps says. args go to
// each.
func runBootstrap(ctx context.Context, m effect.Machine, side setupSide, secrets bool, args []string) error {
	plain, task, err := bootstraps(m, side, secrets)
	if err != nil {
		return err
	}
	if plain {
		if err := runMise(ctx, m, side, append([]string{"bootstrap"}, args...)...); err != nil || !task {
			return err
		}
	}
	if len(args) > 0 {
		args = append([]string{"--"}, args...)
	}
	return runMise(ctx, m, side, append([]string{"run", "secrets"}, args...)...)
}

// runMise runs mise in the side's roles. The frame's check runs /usr/local/bin/ws. mise's input is
// empty, as mise passes a terminal on to each unit's command, where a tool's question would hold
// the setup until a person answers.
func runMise(ctx context.Context, m effect.Machine, side setupSide, args ...string) error {
	argv := append([]string{"-C", side.dir()}, args...)
	return m.PassInput(ctx, nil, setup.MisePath, argv...)
}

// setupSteps returns the resources of setup, in order. Each one plans before it writes. The guard
// comes first, as mise's config trusts the tree, and nothing is written before the tree passes. An
// empty tag takes the tree as it stands.
func setupSteps(ctx context.Context, m effect.Machine, cfg setupConfig, env, tag string) ([]resource.Resource, error) {
	target, err := miseTarget(ctx, m)
	if err != nil {
		return nil, err
	}
	steps := []resource.Resource{
		treeGuard(m, tag),
		setup.MiseBinary{M: m, Release: cfg.Mise, Target: target},
	}
	steps = append(steps, setup.SystemMise(m, env)...)
	steps = append(steps, treeOf(m, cfg, tag))
	return append(steps, setup.Plugin(m, setup.TreeDir, setup.PluginDir, 0)...), nil
}

// planSetup says each change that setup's steps would make, and exits 2 where there is one. Where
// there is none, it asks mise's bootstrap, or the host's task secrets where setup would run it, for
// its plan, whose exit 2 is setup's. A guest's then asks the status, which shows its dotfiles. The
// tree and mise are there to plan by only once the steps have run.
func planSetup(ctx context.Context, m effect.Machine, out effect.Out, side setupSide, steps []resource.Resource, secrets bool) error {
	due, err := setup.PlanSteps(ctx, out, steps)
	if err != nil {
		return err
	}
	if due {
		return engine.ExitStatus{Code: 2}
	}
	plain, task, err := bootstraps(m, side, secrets)
	if err != nil {
		return err
	}
	args := []string{"plan", "--detailed-exitcode"}
	if plain && task {
		// The task would refuse to plan before the plain bootstrap made its inputs.
		out.Say("the task secrets follows the plain bootstrap")
		task = false
	}
	if task {
		err = runMise(ctx, m, side, append([]string{"run", "secrets", "--"}, args...)...)
	} else {
		err = runMise(ctx, m, side, append([]string{"bootstrap"}, args...)...)
	}
	var exit interface{ ExitCode() int }
	if errors.As(err, &exit) && exit.ExitCode() == 2 {
		return engine.ExitStatus{Code: 2}
	}
	if err != nil || !side.dotfiles {
		return err
	}
	differs, err := setup.StatusDiffers(ctx, m, out, "-C", side.dir())
	if differs {
		return engine.ExitStatus{Code: 2}
	}
	return err
}

// miseTarget names mise's binary for this machine by dpkg's architecture: ws sets up x86_64 and
// aarch64 alone.
func miseTarget(ctx context.Context, m effect.Machine) (string, error) {
	arch, err := fetch.Architecture(ctx, m)
	if err != nil {
		return "", err
	}
	switch arch {
	case "amd64":
		return "linux-x64", nil
	case "arm64":
		return "linux-arm64", nil
	}
	return "", fmt.Errorf("ws sets up Linux on x86_64 and aarch64, not on %s", arch)
}
