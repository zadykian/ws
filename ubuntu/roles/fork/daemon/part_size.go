package daemon

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/zadykian/ws/ubuntu/handles"
)

// noReserve is the volume key that leaves a volume's quota unreserved in the pool. A fork's root
// and Docker volume take the parent's sizes, and reserve none, so that a fork costs what it writes.
const noReserve = "zfs.reserve_space=false"

// sizePart gives a fork the parent's limits, GPU and root quota, which the copy keeps, unreserved,
// and an empty Docker volume of the parent's size, unreserved too. Its removal deletes the volume.
func sizePart(s *Service) Part {
	return Part{
		Name: "size",
		Copy: func(ctx context.Context, plan *CopyPlan, f Fork) error {
			dev, ok := plan.Parent.Devices[handles.DockerDevice]
			if !ok {
				return nil
			}
			out, err := incus(ctx, s.M, editLimit, "storage", "volume", "get", handles.Pool, dev["source"], "size")
			if err != nil {
				return err
			}
			size := strings.TrimSpace(string(out))
			if size == "" {
				return fmt.Errorf("the parent's Docker volume %s holds no size", dev["source"])
			}
			vol := handles.DockerVolume(f.Name)
			if _, err := incus(ctx, s.M, editLimit, "storage", "volume", "create", handles.Pool, vol, "size="+size, noReserve); err != nil {
				return err
			}
			plan.Set(handles.DockerDevice, "source", vol)
			return nil
		},
		Created: func(ctx context.Context, f Fork) error {
			_, err := incus(ctx, s.M, editLimit, "storage", "volume", "set", handles.Pool, "container/"+f.Name, noReserve)
			return err
		},
		Removed: func(ctx context.Context, f Fork) error {
			vols, err := customVolumes(ctx, s.M)
			if err != nil || !slices.Contains(vols, handles.DockerVolume(f.Name)) {
				return err
			}
			_, err = incus(ctx, s.M, deleteLimit, "storage", "volume", "delete", handles.Pool, handles.DockerVolume(f.Name))
			return err
		},
	}
}
