package cli

import (
	"context"
	"errors"
	"io/fs"

	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/ubuntu/handles"
	"github.com/zadykian/ws/ubuntu/roles/registry"
	"github.com/zadykian/ws/ubuntu/values"
)

// newRegistryCmd returns ws ubuntu host registry: the registry role's commands.
func newRegistryCmd(p enginecli.Env, u effect.Units) *cobra.Command {
	return enginecli.Group("registry", "the registry role's commands: the mirrors of the image registries and the build cache's registry", registryDatasets(p), registryInstances(p, u), registryWipe(p, u))
}

// registryDatasets returns ws ubuntu host registry datasets, which state/registry-datasets runs.
func registryDatasets(p enginecli.Env) *cobra.Command {
	return procedure("datasets", "make the datasets that hold the mirrors and the build cache, or set their sizes",
		"It makes "+handles.Pool+"/"+registry.Parent+", which holds no files, "+handles.Pool+"/"+registry.Mirrors+
			", mounted at "+registry.MirrorsMount+" by its own unit, and "+handles.Pool+"/"+registry.Cache+", mounted at "+
			registry.CacheMount+". The last two hold a quota and a reservation of WS_REGISTRY's mirror and cache, so that no "+
			"guest's data takes their space. A run sets a changed size and leaves each dataset that holds what it should.",
		func(context.Context, effect.Out) ([]resource.Resource, error) {
			v, err := values.LoadHost(p.Machine, hostVars)
			if err != nil {
				return nil, err
			}
			return registry.Datasets(p.Machine, v.Registry.MirrorBytes(), v.Registry.CacheBytes()), nil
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
			"Nth port. A registry keeps its port while it stays in the list, and a dropped one keeps it from any other, as "+
			"a fork's Docker may still name it. A new one takes the lowest port that none holds, or else the port dropped first.",
		func(context.Context, effect.Out) ([]resource.Resource, error) {
			v, err := values.LoadHost(p.Machine, hostVars)
			if err != nil {
				return nil, err
			}
			return registry.Instances(p.Machine, u, v.Registry)
		})
}

// registryWipe returns ws ubuntu host registry wipe, which ws-registry-wipe.service runs.
func registryWipe(p enginecli.Env, u effect.Units) *cobra.Command {
	return &cobra.Command{
		Use:   "wipe",
		Short: "empty the mirrors' dataset and the build cache's once each passes 80% of its quota",
		Long: "It reads the bytes that each of " + handles.Pool + "/" + registry.Mirrors + " and " + handles.Pool + "/" + registry.Cache +
			" refers to against its refquota. A dataset past 80% has its registries' units stopped, what is below its mount " +
			"removed, the mount kept, and the units started again. A dataset at or under the mark is left alone, so a run by " +
			"hand does what the timer does. The registry keeps no time of use, so a wiped dataset starts cold.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			file, err := values.ReadMirrors(p.Machine)
			if err != nil && !errors.Is(err, fs.ErrNotExist) {
				return err
			}
			term := effect.NewTerminal(c.ErrOrStderr())
			defer term.Flush()
			return registry.Wipe{M: p.Machine, U: u}.Run(c.Context(), linesOf(term, c.CommandPath()), registry.Targets(file))
		},
	}
}
