package cli

import (
	"context"
	"errors"
	"io"

	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/ubuntu/roles/docker"
)

// newGuestDockerCmd returns ws ubuntu guest docker. The host's Docker pulls direct, so
// newHostDockerCmd holds no mirrors.
func newGuestDockerCmd(p enginecli.Env, u effect.Units) *cobra.Command {
	return enginecli.Group("docker", "Docker's pulls through the host's mirrors, and its containers around an upgrade",
		dockerMirrors(p), dockerUpgrade(p, u, "guest"))
}

func newHostDockerCmd(p enginecli.Env, u effect.Units) *cobra.Command {
	return enginecli.Group("docker", "Docker's containers around an upgrade of it", dockerUpgrade(p, u, "host"))
}

// dockerUpgrade returns the two commands that apt's hook of side's docker role runs around dpkg.
func dockerUpgrade(p enginecli.Env, u effect.Units, side string) *cobra.Command {
	return enginecli.Group("upgrade", "stop Docker's containers before its upgrade, and start them after",
		dockerUpgradeStep(p, "before", "stop the running containers where apt upgrades Docker or containerd",
			"apt's hook runs it before each run of dpkg, with apt's plan on standard input. Where the plan upgrades "+
				"neither, it does nothing. It fails, and so holds the upgrade back, where a container does not stop.",
			func(c *cobra.Command) error {
				plan, err := io.ReadAll(c.InOrStdin())
				if err != nil {
					return err
				}
				// apt runs nothing after a cut hook, so a signal ends in the containers' start.
				ctx, stop := enginecli.UntilSignal(c.Context())
				defer stop()
				return docker.Upgrade{M: p.Machine, U: u, Out: c.OutOrStdout(), Side: side}.Before(ctx, string(plan))
			}),
		dockerUpgradeStep(p, "after", "start the containers that an upgrade of Docker stopped",
			"apt's hook runs it after each run of dpkg, a failed one too, and ws-docker-start.service at each boot, for "+
				"an upgrade that a power cut ended. It names a container that does not start and exits 0, as apt's own "+
				"work is done. Run it by hand once that is mended.",
			func(c *cobra.Command) error {
				ctx, stop := enginecli.UntilSignal(c.Context())
				defer stop()
				return docker.Upgrade{M: p.Machine, U: u, Out: c.OutOrStdout(), Side: side}.After(ctx)
			}))
}

func dockerUpgradeStep(p enginecli.Env, use, short, long string, step func(*cobra.Command) error) *cobra.Command {
	return &cobra.Command{
		Use: use, Short: short, Long: long, Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			if p.Euid != 0 {
				return errors.New("run it as root")
			}
			return step(c)
		},
	}
}

func dockerMirrors(p enginecli.Env) *cobra.Command {
	return procedure("mirrors", "name the host's mirrors in Docker's registry settings",
		"It names each mirror that the host pushes, on this guest's loopback, before the upstream's own "+
			"server, which takes over where the mirror fails. A file that ws did not write stays. Docker reads "+
			"the files on each pull, so no restart follows.",
		func(context.Context, effect.Out) ([]resource.Resource, error) {
			return docker.Mirrors(p.Machine)
		})
}
