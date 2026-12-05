package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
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
	"github.com/zadykian/ws/engine/core/update"
	"github.com/zadykian/ws/internal/agekey"
	"github.com/zadykian/ws/internal/setup"
)

// setupSide is what a side's setup differs in: its name, its values, whether it runs in a container
// alone, and whether it keeps the secrets or dotfiles. A host keeps its guests' secrets: it alone
// runs the secrets task, and ends by its secrets key's recipient.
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
// SigNoz and ends its tunnel, so setup refuses a guest's on a machine outside a container.
func (s setupSide) env(m effect.Machine) (string, error) {
	if s.container && !kind.InContainer(m) {
		return "", errors.New("this machine is no container, and a guest runs in one under a host: " +
			"set the machine up as a host, by ws ubuntu host setup")
	}
	return s.name, nil
}

// dir is where mise's bootstrap runs: the side's roles, in the tree.
func (s setupSide) dir() string { return path.Join(setup.TreeDir, "ubuntu", s.name) }

// cloneDir is the host's clone of ws's secrets, which the task secrets makes on its first run.
const cloneDir = "/var/lib/ws/secrets"

// aboveTree lists the directories above the tree and mise's system plugin, which mise ignores the
// plugin below where anyone but root may write one.
var aboveTree = []string{"/", "/usr", "/usr/share", "/opt"}

// setupConfig is what ws ubuntu SIDE setup takes from the build, which the tests replace.
type setupConfig struct {
	// Mise is the release of mise that setup installs.
	Mise setup.MiseRelease
	// Repo is where the tree's tag is fetched from.
	Repo string
	// Enter readies the process. It sets umask 022, so that the tree stays root's alone for the
	// guard of the next run. It changes to /, as mise loads the config of the directory it runs
	// in, and a checkout there is not the tree. Nil does neither.
	Enter func() error
}

// liveSetup is the config of a run on the machine.
func liveSetup() setupConfig {
	return setupConfig{Mise: setup.PinnedMise, Repo: setup.Repo, Enter: func() error {
		syscall.Umask(0o022)
		return os.Chdir("/")
	}}
}

// newSetupCmd returns ws ubuntu SIDE setup, which sets the server up as root. It checks the system and
// installs mise at the release that ws pins. It checks the tree of this ws's release out behind
// the guard, links the plugin and runs mise's bootstrap.
func newSetupCmd(p enginecli.Env, cfg setupConfig, side setupSide) *cobra.Command {
	c := &cobra.Command{
		Use:   "setup",
		Short: "set the " + side.name + " up, as root",
		Long: "It refuses a user but root, a system but Ubuntu 26.04, and a tree or a directory above it " +
			"that others may write, before any write. It installs mise at the version ws pins, checked " +
			"against its SHA-256, where mise --version differs, and writes " + setup.MisercPath + " and " +
			setup.ConfigPath + ". It checks this ws's release tag out in " + setup.TreeDir + ", cleans the tree, " +
			"links its plugin into mise's, and runs mise's bootstrap in the " + side.name + "'s roles. " +
			"A second run changes nothing.\n\n" + secretsKeyHelp(side) +
			"A ws that names no release tag, devel included, is refused: pass --in-place to run the tree " +
			"in " + setup.TreeDir + " as it stands, after the guard. So is a ws of another version than " +
			update.File + ", which the units run, or one where that file is missing, --in-place included: " +
			"ws update --version installs a release there.\n\n" +
			planHelp(side) + "It exits 0 where nothing would change and 2 where something would.",
		Args: cobra.NoArgs,
	}
	inPlace := c.Flags().Bool("in-place", false, "run the tree in "+setup.TreeDir+" as it stands, after the guard")
	plan := c.Flags().Bool("plan", false, planFlag(side))
	secrets := new(bool)
	if side.secretsKey {
		secrets = c.Flags().Bool("secrets", false, "run the task secrets, which clones the secrets on its first run")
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

// secretsKeyHelp is the help of --secrets and of the line that a side with a secrets key ends by.
func secretsKeyHelp(side setupSide) string {
	if !side.secretsKey {
		return ""
	}
	return "--secrets runs the task secrets in its place, which clones the secrets on its first run and " +
		"runs the bootstrap under them. Without it, setup runs the task where " + cloneDir + " stands.\n\n" +
		"Its last line is the secrets key's recipient, from " + agekey.SecretsKeyPub + ", and its fingerprint, " +
		"which ws macos secrets add HOST shows to compare.\n\n"
}

// planHelp is the help of --plan.
func planHelp(side setupSide) string {
	if !side.secretsKey {
		return "--plan plans these steps, and mise's bootstrap where none of them is due. "
	}
	return "--plan plans these steps, and mise's bootstrap, or the task where setup would run it, where " +
		"none of them is due. The task fetches the secrets first, and the plan changes nothing else. "
}

// planFlag is the line of --plan. A host's plan runs the task, which fetches the secrets' clone.
func planFlag(side setupSide) string {
	line := "plan setup's steps, and mise's where none is due: exit 2 where a change is due, and change nothing"
	if side.secretsKey {
		return line + " but the secrets' clone"
	}
	return line
}

// printSecretsKey prints the secrets key's recipient and its fingerprint. The bootstrap made the file, so a
// run that ended well and finds none, or another form, fails.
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

// runBootstrap runs mise's bootstrap. On a host it runs the task secrets instead, where secrets is
// set or the clone stands, so that a later run stays under them. A guest's host keeps its secrets.
func runBootstrap(ctx context.Context, m effect.Machine, side setupSide, secrets bool, args []string) error {
	if !side.secretsKey {
		return runMise(ctx, m, side, append([]string{"bootstrap"}, args...)...)
	}
	if !secrets {
		_, err := m.Stat(cloneDir)
		switch {
		case err == nil:
			secrets = true
		case !errors.Is(err, fs.ErrNotExist):
			return err
		}
	}
	if !secrets {
		return runMise(ctx, m, side, append([]string{"bootstrap"}, args...)...)
	}
	if len(args) > 0 {
		args = append([]string{"--"}, args...)
	}
	return runMise(ctx, m, side, append([]string{"run", "secrets"}, args...)...)
}

// runMise runs mise in the side's roles. The frame's checks run /usr/local/bin/ws.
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
	holds := ""
	if tag == "" {
		holds = "mise.toml"
	}
	steps := []resource.Resource{
		setup.Guard{M: m, Dir: setup.TreeDir, Above: aboveTree, Holds: holds},
		setup.MiseBinary{M: m, Release: cfg.Mise, Target: target},
	}
	steps = append(steps, setup.SystemMise(m, env)...)
	steps = append(steps, setup.Checkout{M: m, Dir: setup.TreeDir, Repo: cfg.Repo, Tag: tag, InPlace: tag == ""})
	return append(steps, setup.Plugin(m, setup.TreeDir, setup.PluginDir, 0)...), nil
}

// planSetup says each change that setup's steps would make, and exits 2 where there is one. Where
// there is none, it asks mise's bootstrap, or the host's task secrets where setup would run it, for its
// plan, whose exit 2 is setup's. A guest's then asks the status, which shows its dotfiles. The tree
// and mise are there to plan by only once the steps have run.
func planSetup(ctx context.Context, m effect.Machine, out effect.Out, side setupSide, steps []resource.Resource, secrets bool) error {
	due, err := setup.PlanSteps(ctx, out, steps)
	if err != nil {
		return err
	}
	if due {
		return engine.ExitStatus{Code: 2}
	}
	err = runBootstrap(ctx, m, side, secrets, []string{"plan", "--detailed-exitcode"})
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
