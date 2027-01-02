package daemon

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"sync"
)

// forksDir holds a directory a fork, where the service mounts the fork's root dataset. It lasts
// over a reboot, as Incus starts a guest before the service runs, and a disk whose source is
// missing fails that start.
const forksDir = "/var/lib/ws/forks"

// mountinfo lists the host's mounts, as the service holds no mount namespace of its own.
const mountinfo = "/proc/self/mountinfo"

// rootfs is the directory of a container's dataset that holds its root. An empty one under the
// mount point stands in for it while nothing is mounted there.
const rootfs = "rootfs"

// mounts shows each fork's root in each of its ancestors, from its create to its removal, running
// or stopped. The host holds a read-only mount of the root only while an ancestor binds it. Incus
// sets the dataset's mountpoint as it mounts a volume, and ZFS then takes another mount of it
// down. pool is read once. going holds each fork from its Removing to its Removed, which no
// reconcile shows again.
type mounts struct {
	s     *Service
	mu    sync.Mutex
	pool  string
	going map[string]bool
}

// mountsPart gives each ancestor a device of a fork's root at its create, and takes them at its
// removal. Between the two, it binds the device again in an ancestor that shows none of the root.
func mountsPart(s *Service) Part {
	m := &mounts{s: s, going: map[string]bool{}}
	return Part{Name: "mounts", Created: m.created, Started: m.forkStarted, Removing: m.removing, Removed: m.removed,
		InstanceStarted: m.started, Reconcile: func(ctx context.Context, _ *Tree) error { return m.reconcile(ctx) },
		Drift: m.drift}
}

func mountDir(name string) string { return filepath.Join(forksDir, name) }

// created drops the devices of the parent's forks that the copy took, so a fork sees none of its
// parent's or a sibling's. Then it gives each ancestor the fork's device, over the root's mount.
func (m *mounts) created(ctx context.Context, f Fork) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	all, err := Instances(ctx, m.s.M)
	if err != nil {
		return err
	}
	at := slices.IndexFunc(all, func(i Instance) bool { return i.Name == f.Name })
	if at < 0 {
		return fmt.Errorf("the fork %s is not in Incus's list after its copy", f.Name)
	}
	if err := m.detach(ctx, f.Name, forkDevices(all[at].Devices)...); err != nil {
		return err
	}
	byName := instancesByName(all)
	return m.during(ctx, f.Name, func(again bool) error {
		for _, anc := range NewTree(all).Ancestors(f.Name) {
			if err := m.retake(ctx, again, byName[anc], f.Name, f.ID); err != nil {
				return err
			}
		}
		return nil
	})
}

// removing takes the fork's device from each instance that holds it, as an ancestor's bind keeps
// the dataset busy. Then it takes a mount that stayed, and the directory. A failed device keeps
// both.
func (m *mounts) removing(ctx context.Context, f Fork) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.going[f.Name] = true
	all, err := Instances(ctx, m.s.M)
	if err != nil {
		return err
	}
	for _, i := range all {
		for _, dev := range forkDevices(i.Devices) {
			if i.Devices[dev]["path"] == devicePath(f.Name) {
				if err := m.detach(ctx, i.Name, dev); err != nil {
					return err
				}
			}
		}
	}
	return m.unmount(ctx, f.Name)
}

// removed ends the removal that removing began, as Incus has deleted the fork or kept it.
func (m *mounts) removed(_ context.Context, f Fork) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.going, f.Name)
	return nil
}

// reconcile makes a born fork's lost directory again, and takes down a mount that a crash left
// there, which an ancestor's next start would bind and keep. Then it brings the ancestors' devices
// in line, and unmounts and removes the directory of each name that no fork holds. It lists Incus
// under mu, so a create's device is either in the list or not yet made, and no during runs.
func (m *mounts) reconcile(ctx context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	all, err := Instances(ctx, m.s.M)
	if err != nil {
		return err
	}
	forks := map[string]bool{}
	var errs []error
	for _, i := range all {
		st := ParseState(i.Config)
		if !st.IsFork() {
			continue
		}
		forks[i.Name] = true
		if !st.Born.IsZero() && !m.going[i.Name] {
			errs = append(errs, m.dirs(i.Name), m.down(ctx, i.Name))
		}
	}
	if err := m.align(ctx, all); err != nil {
		// A device that stays names its directory, whose loss fails a stopped ancestor's start.
		return errors.Join(append(errs, err)...)
	}
	names, err := m.s.M.ReadDir(forksDir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return errors.Join(append(errs, err)...)
	}
	for _, name := range names {
		if !forks[name] {
			errs = append(errs, m.unmount(ctx, name))
		}
	}
	return errors.Join(errs...)
}
