package daemon

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/zadykian/ws/ubuntu/handles"
)

// noReserve is the volume key that leaves a volume's quota unreserved in the pool. A fork's root
// and Docker volume take the parent's sizes, and reserve none, so that a fork costs what it writes.
const noReserve = "zfs.reserve_space=false"

// rootDevice is the device of an instance's root disk, as the incus role names it.
const rootDevice = "root"

// rootSizes holds a new fork's root size from its copy to its Created hook.
type rootSizes struct {
	mu   sync.Mutex
	size map[string]string
}

func (r *rootSizes) put(name, size string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.size[name] = size
}

// take returns the size held for name, and holds it no longer.
func (r *rootSizes) take(name string) string {
	r.mu.Lock()
	defer r.mu.Unlock()
	size := r.size[name]
	delete(r.size, name)
	return size
}

// sizePart gives a fork the parent's limits and GPU, which the copy keeps, and the parent's root
// quota. It gives it an empty Docker volume of the parent's size too, and reserves neither. Its
// removal deletes the volume.
func sizePart(s *Service) Part {
	roots := &rootSizes{size: map[string]string{}}
	return Part{
		Name: "size",
		Copy: func(ctx context.Context, plan *CopyPlan, f Fork) error {
			if err := dockerVolume(ctx, s, plan, f); err != nil {
				return err
			}
			// Incus reserves a copy's root by its device's size before a hook can unreserve it, which
			// fails on a pool with less free. So the copy takes no size, and Created sets it.
			if size := plan.Parent.Devices[rootDevice]["size"]; size != "" {
				plan.Set(rootDevice, "size", "")
				roots.put(f.Name, size)
			}
			return nil
		},
		Created: func(ctx context.Context, f Fork) error {
			size := roots.take(f.Name)
			if _, err := incus(ctx, s.M, editLimit, "storage", "volume", "set", handles.Pool, "container/"+f.Name, noReserve); err != nil || size == "" {
				return err
			}
			_, err := incus(ctx, s.M, editLimit, "config", "device", "set", f.Name, rootDevice, "size="+size)
			return err
		},
		Removed: func(ctx context.Context, f Fork) error {
			roots.take(f.Name)
			vols, err := customVolumes(ctx, s.M)
			if err != nil || !slices.Contains(vols, handles.DockerVolume(f.Name)) {
				return err
			}
			_, err = incus(ctx, s.M, deleteLimit, "storage", "volume", "delete", handles.Pool, handles.DockerVolume(f.Name))
			return err
		},
	}
}

// dockerVolume makes the fork's Docker volume, of the parent's volume's size and unreserved, and
// names it in the copy's device. A parent with no such device gets none.
func dockerVolume(ctx context.Context, s *Service, plan *CopyPlan, f Fork) error {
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
}
