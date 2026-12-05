package cli

import (
	"context"

	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/ubuntu/roles/incus"
	"github.com/zadykian/ws/ubuntu/roles/registry"
	"github.com/zadykian/ws/ubuntu/values"
)

// newRegistryCmd returns ws ubuntu host registry: the registry role's commands.
func newRegistryCmd(p enginecli.Env) *cobra.Command {
	return enginecli.Group("registry", "the registry role's commands: the mirrors of the image registries", registryDatasets(p))
}

// registryDatasets returns ws ubuntu host registry datasets, which state/registry-datasets runs.
func registryDatasets(p enginecli.Env) *cobra.Command {
	return procedure("datasets", "make the dataset that holds the mirrors, or set its size",
		"It makes "+incus.PoolName+"/"+registry.Parent+", which holds no files, and "+incus.PoolName+"/"+registry.Mirrors+
			", mounted at "+registry.MirrorsMount+" by its own unit. The second holds a quota and a reservation of "+
			"WS_REGISTRY's mirror, so that no guest's data takes its space. A run sets a changed size and "+
			"leaves each dataset that holds what it should.",
		func(context.Context, effect.Out) ([]resource.Resource, error) {
			v, err := values.LoadHost(p.Machine, hostVars)
			if err != nil {
				return nil, err
			}
			return registry.Datasets(p.Machine, incus.PoolName, v.Registry.MirrorBytes()), nil
		})
}
