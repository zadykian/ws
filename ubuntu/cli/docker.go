package cli

import (
	"context"

	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/ubuntu/roles/docker"
	"github.com/zadykian/ws/ubuntu/values"
)

// newDockerCmd returns ws ubuntu guest docker: the docker role's commands.
func newDockerCmd(p enginecli.Env) *cobra.Command {
	return enginecli.Group("docker", "the docker role's commands: Docker's pulls through the host's mirrors", dockerMirrors(p))
}

// dockerMirrors returns ws ubuntu guest docker mirrors, which state/docker-mirrors runs.
func dockerMirrors(p enginecli.Env) *cobra.Command {
	return procedure("mirrors", "name the host's mirrors in Docker's registry settings",
		"It writes "+docker.HostsFile("UPSTREAM")+" for each mirror of "+values.MirrorsFile+", which the host pushes: the "+
			"mirror's address on this guest's loopback first, then the upstream's own server, where the mirror fails. It removes "+
			"the file of a mirror that the list lacks, where ws wrote it. A file that ws did not write stays. Docker reads it on "+
			"each pull, so no restart follows.",
		func(context.Context, effect.Out) ([]resource.Resource, error) {
			return docker.Mirrors(p.Machine)
		})
}
