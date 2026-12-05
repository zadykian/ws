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
func newRegistryCmd(p enginecli.Env, u effect.Units) *cobra.Command {
	return enginecli.Group("registry", "the registry role's commands: the mirrors of the image registries and the build cache's registry", registryDatasets(p), registryInstances(p, u))
}

// registryDatasets returns ws ubuntu host registry datasets, which state/registry-datasets runs.
func registryDatasets(p enginecli.Env) *cobra.Command {
	return procedure("datasets", "make the datasets that hold the mirrors and the build cache, or set their sizes",
		"It makes "+incus.PoolName+"/"+registry.Parent+", which holds no files, "+incus.PoolName+"/"+registry.Mirrors+
			", mounted at "+registry.MirrorsMount+" by its own unit, and "+incus.PoolName+"/"+registry.Cache+", mounted at "+
			registry.CacheMount+". The last two hold a quota and a reservation of WS_REGISTRY's mirror and cache, so that no "+
			"guest's data takes their space. A run sets a changed size and leaves each dataset that holds what it should.",
		func(context.Context, effect.Out) ([]resource.Resource, error) {
			v, err := values.LoadHost(p.Machine, hostVars)
			if err != nil {
				return nil, err
			}
			return registry.Datasets(p.Machine, incus.PoolName, v.Registry.MirrorBytes(), v.Registry.CacheBytes()), nil
		})
}

// registryInstances returns ws ubuntu host registry instances, which state/registry-instances runs.
func registryInstances(p enginecli.Env, u effect.Units) *cobra.Command {
	return procedure("instances", "run the build cache's registry and a mirror for each registry of WS_REGISTRY, and name the mirrors for the guests",
		"It writes "+registry.ConfigFile(registry.CacheName)+" and enables and starts "+registry.Service(registry.CacheName)+
			", the writable registry for the build cache. It writes "+registry.ConfigFile("UPSTREAM")+" for each registry of WS_REGISTRY and enables and starts "+
			registry.Service("UPSTREAM")+", which restarts where the config changes. A registry that the list lacks has its "+
			"unit stopped and disabled, then its config and its data removed. It writes "+values.MirrorsFile+" last: each "+
			"mirror, its upstream's server and its address on a guest's loopback. A first run gives the Nth registry the "+
			"Nth port. A registry keeps its port while it stays in the list, and a new one takes the lowest free one.",
		func(context.Context, effect.Out) ([]resource.Resource, error) {
			v, err := values.LoadHost(p.Machine, hostVars)
			if err != nil {
				return nil, err
			}
			return registry.Instances(p.Machine, u, v.Registry)
		})
}
