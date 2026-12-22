package incus

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/ubuntu/roles/incus/object"
)

// volumeKind is a custom volume of the pool. The list holds custom volumes alone, as an
// instance's own volume has its instance's name.
var volumeKind = object.Kind{
	Noun:   "storage volume",
	List:   []string{"storage", "volume", "list", PoolName, "type=custom"},
	Create: []string{"storage", "volume", "create", PoolName, object.NameArg},
	Edit:   []string{"storage", "volume", "edit", PoolName, object.NameArg},
	Keys:   []string{"description", "config"},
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
