package cli

import (
	"context"
	"errors"
	"io/fs"

	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/ubuntu/roles/registry"
	"github.com/zadykian/ws/ubuntu/values"
)

func newRegistryCmd(p enginecli.Env, u effect.Units) *cobra.Command {
	return enginecli.Group("registry", "the registry role's commands: the mirrors of the image registries", registryDatasets(p), registryInstances(p, u), registryWipe(p, u))
}

func registryDatasets(p enginecli.Env) *cobra.Command {
	return procedure("datasets", "make the dataset that holds the mirrors, or set its size",
		"The mirrors' dataset holds a quota and a reservation of WS_REGISTRY's mirror, so that no guest's "+
			"data takes its space. A share takes its part of the pool's size, as zpool lists it. "+
			"A run sets a changed size.",
		func(ctx context.Context, _ effect.Out) ([]resource.Resource, error) {
			v, err := values.LoadHost(p.Machine, hostVars)
			if err != nil {
				return nil, err
			}
			if v, err = sizedHost(ctx, p.Machine, v); err != nil {
				return nil, err
			}
			return registry.Datasets(p.Machine, v.Registry.MirrorBytes()), nil
		})
}

func registryInstances(p enginecli.Env, u effect.Units) *cobra.Command {
	return procedure("instances", "run a mirror for each registry of WS_REGISTRY, and name the mirrors for the guests",
		"A registry that WS_REGISTRY lacks has its unit stopped, then its config and its data removed. A "+
			"registry keeps its port while it stays in the list, and a dropped one keeps it from any other, as a "+
			"fork's Docker may still name it. A new one takes the lowest free port, or else the port dropped first.",
		func(context.Context, effect.Out) ([]resource.Resource, error) {
			v, err := values.LoadHost(p.Machine, hostVars)
			if err != nil {
				return nil, err
			}
			return registry.Instances(p.Machine, u, v.Registry)
		})
}

func registryWipe(p enginecli.Env, u effect.Units) *cobra.Command {
	return &cobra.Command{
		Use:   "wipe",
		Short: "empty the mirrors' dataset once it passes 80% of its quota",
		Long: "Past 80% of the dataset's refquota, the mirrors stop, the dataset is emptied below its mount, and " +
			"they start again once ZFS has freed the space. At or under the mark nothing changes, so a run by hand does what the timer does. " +
			"The mirrors start cold after a wipe, as the registry keeps no time of use.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			file, err := values.ReadMirrors(p.Machine)
			if err != nil && !errors.Is(err, fs.ErrNotExist) {
				return err
			}
			term := effect.NewTerminal(c.ErrOrStderr())
			defer term.Flush()
			return registry.Wipe{M: p.Machine, U: u}.Run(c.Context(), linesOf(term, c.CommandPath()), registry.TargetOf(file))
		},
	}
}
