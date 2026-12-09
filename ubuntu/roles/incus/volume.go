package incus

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/ubuntu/handles"
	"github.com/zadykian/ws/ubuntu/roles/incus/object"
	"github.com/zadykian/ws/ubuntu/values"
)

// volumeKind is a custom volume of the pool ws. The list holds custom volumes alone, as an
// instance's own volume has its instance's name. A volume's keys that an edit takes are
// description and config.
var volumeKind = object.Kind{
	Noun:   "storage volume",
	List:   []string{"storage", "volume", "list", PoolName, "type=custom"},
	Create: []string{"storage", "volume", "create", PoolName, object.NameArg},
	Edit:   []string{"storage", "volume", "edit", PoolName, object.NameArg},
	Keys:   []string{"description", "config"},
}

// Volume is the custom volume name of the pool, which config declares: its keys are the volume's
// own, as size. It holds no snapshot schedule unless config names one, so a schedule that
// something else set is dropped.
func Volume(m effect.Machine, name, description string, config map[string]any) object.Object {
	want := map[string]any{"snapshots.schedule": nil}
	for k, v := range config {
		want[k] = v
	}
	return object.Object{M: m, Kind: volumeKind, Name: name, Want: map[string]any{"description": description, "config": want}}
}

// DockerVolume is the volume of the guest g's Docker data, of the size that its values give. The
// pool reserves it as it does a guest's disk. It takes no daily snapshot: Docker's data can be
// pulled or built again.
func DockerVolume(m effect.Machine, g values.Guest) object.Object {
	return Volume(m, handles.DockerVolume(g.Name), "ws's Docker data of "+g.Name, map[string]any{"size": g.Docker})
}

// CustomVolumes returns the names of the pool's custom volumes.
func CustomVolumes(ctx context.Context, m effect.Machine) ([]string, error) {
	out, err := m.Run(ctx, "incus", "storage", "volume", "list", PoolName, "type=custom", "--format", "csv", "--columns", "n")
	if err != nil {
		return nil, err
	}
	return strings.Fields(string(out)), nil
}

// RemoveVolume deletes the custom volume vol where the pool holds it. Incus refuses to delete a
// volume that an instance uses, so the instance goes first.
func RemoveVolume(ctx context.Context, m effect.Machine, vol string) error {
	vols, err := CustomVolumes(ctx, m)
	if err != nil {
		return err
	}
	if !slices.Contains(vols, vol) {
		return nil
	}
	return DeleteVolume(ctx, m, vol)
}

// DeleteVolume deletes the custom volume vol with no list first, for a caller that has just listed
// the pool's volumes.
func DeleteVolume(ctx context.Context, m effect.Machine, vol string) error {
	if _, err := m.Run(ctx, "incus", "storage", "volume", "delete", PoolName, vol); err != nil {
		return fmt.Errorf("delete the volume %s: %w", vol, err)
	}
	return nil
}

// HasVolume tells whether the pool holds the custom volume vol.
func HasVolume(ctx context.Context, m effect.Machine, vol string) (bool, error) {
	out, err := m.Run(ctx, "incus", "storage", "volume", "list", PoolName, "type=custom", "--format", "csv", "--columns", "n")
	return slices.Contains(strings.Fields(string(out)), vol), err
}
