package cli

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/signal"
	"syscall"

	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/macos/roles/secrets"
)

// macAge is the age that init seals the fleet key by, and enroll opens it by. The Nano's plugin runs
// outside the Machine, so a test of the command puts an age of X25519 keys alone in its place. age
// runs the plugin with ws's own environment, so ws's pinned copy goes first on PATH there, and no
// ssh agent is named, as for fnox. ssh and git's signing name their agents themselves.
var macAge = func(errOut io.Writer) secrets.Age {
	// Setenv fails on a name with "=" or a NUL alone, which neither name nor its value holds.
	_ = os.Setenv("PATH", secrets.PluginPath(os.Getenv("PATH")))
	_ = os.Setenv(secrets.AgentSocket, "")
	return secrets.NewPluginAge(errOut)
}

func newSecretsCmd(p enginecli.Env, server *string) *cobra.Command {
	return enginecli.Group("secrets", "the commands of the secrets repository, which fnox keeps",
		newSecretsInitCmd(p, server))
}

func newSecretsInitCmd(p enginecli.Env, server *string) *cobra.Command {
	return &cobra.Command{
		Use:   "init",
		Short: "set the secrets repository up with the Nano, a backup key and the fleet key",
		Long: "Have the YubiKey Nano at hand: making its age identity asks its PIN and a touch, and the change's commit a card's. Where " +
			"fnox.toml lacks them, it makes the backup key, whose secret line it prints once to keep safe, and " +
			"the fleet key that the hosts share. Run it again once a release of ws declares a new input, which it adds by a pull request.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			if p.Euid == 0 {
				return errors.New("run it as yourself, not root")
			}
			if *server != "" {
				return errors.New("init takes no --server")
			}
			// A Ctrl-C or a SIGTERM ends the context, not ws, so that init still removes its clone.
			ctx, stop := signal.NotifyContext(c.Context(), syscall.SIGINT, syscall.SIGTERM)
			defer stop()
			return secrets.Init{M: p.Machine, Getenv: p.Getenv, Age: macAge(c.ErrOrStderr()),
				Out: c.OutOrStdout(), In: c.InOrStdin()}.Run(ctx)
		},
	}
}

// macKeyFile is fnox's key file, which holds the Nano's stub. It refuses a Mac where secrets init
// never ran.
func macKeyFile(p enginecli.Env) (string, error) {
	keyFile, err := secrets.KeyFile(p.Getenv)
	if err != nil {
		return "", err
	}
	if _, err := p.Machine.Stat(keyFile); errors.Is(err, fs.ErrNotExist) {
		return "", fmt.Errorf("no fnox key file %s: run ws macos secrets init first", keyFile)
	} else if err != nil {
		return "", fmt.Errorf("cannot stat fnox's key file %s: %w", keyFile, err)
	}
	return keyFile, nil
}
