package daemon

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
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
	mu    fairLock
	pool  string
	going map[string]bool
}

// mountsPart gives each ancestor a device of a fork's root at its create, and takes them at its
// removal. Between the two, it binds the device again in an ancestor that shows none of the root.
func mountsPart(s *Service) Part {
	m := &mounts{s: s, mu: newFairLock(), going: map[string]bool{}}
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
	table, err := m.mountLines(mountinfo)
	if err != nil {
		return err
	}
	return m.unmount(ctx, table, f.Name)
}

// removed ends the removal that removing began, as Incus has deleted the fork or kept it.
func (m *mounts) removed(_ context.Context, f Fork) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.going, f.Name)
	return nil
}

// reconcile mends the forks' directories. Then it brings the ancestors' devices in line, in batches,
// and removes the directory of each name that no fork holds. It tells those by the last batch's list,
// as an older one lacks the fork of a create that came between two batches.
func (m *mounts) reconcile(ctx context.Context) error {
	p, begun, failed := m.newPass(""), false, false
	return m.batches(ctx, func(all []Instance) (more bool, err error) {
		var mended error
		if !begun {
			begun, mended = true, m.mend(ctx, all)
		}
		if more, err = p.next(ctx, all); !more {
			err = errors.Join(err, m.dropStrays(ctx, all))
		}
		failed = failed || err != nil
		// A device that stays names its directory, whose loss fails a stopped ancestor's start.
		if !more && !failed {
			err = m.sweep(ctx, all)
		}
		return more, errors.Join(mended, err)
	})
}

// mend makes a born fork's lost directory again, and takes down a mount that a crash left there,
// which an ancestor's next start would bind and keep. The caller holds mu, so no during runs.
func (m *mounts) mend(ctx context.Context, all []Instance) error {
	var born []string
	var errs []error
	for _, i := range all {
		if st := ParseState(i.Config); st.IsFork() && !st.Born.IsZero() && !m.going[i.Name] {
			born = append(born, i.Name)
			errs = append(errs, m.dirs(i.Name))
		}
	}
	table, err := m.mountLines(mountinfo)
	if err != nil {
		return errors.Join(append(errs, err)...)
	}
	for _, name := range born {
		errs = append(errs, m.down(ctx, table, name))
	}
	return errors.Join(errs...)
}

// sweep unmounts and removes the directory of each name that no fork of the list holds.
func (m *mounts) sweep(ctx context.Context, all []Instance) error {
	names, err := m.s.M.ReadDir(forksDir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	forks := map[string]bool{}
	for _, i := range all {
		forks[i.Name] = ParseState(i.Config).IsFork()
	}
	gone := slices.DeleteFunc(names, func(name string) bool { return forks[name] })
	if len(gone) == 0 {
		return nil
	}
	table, err := m.mountLines(mountinfo)
	if err != nil {
		return err
	}
	var errs []error
	for _, name := range gone {
		errs = append(errs, m.unmount(ctx, table, name))
	}
	return errors.Join(errs...)
}
