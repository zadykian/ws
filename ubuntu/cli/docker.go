package cli

import (
	"context"

	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/ubuntu/roles/docker"
)

func newDockerCmd(p enginecli.Env) *cobra.Command {
	return enginecli.Group("docker", "the docker role's commands: Docker's pulls through the host's mirrors", dockerMirrors(p))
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
