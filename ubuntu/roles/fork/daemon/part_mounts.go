package daemon

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/zadykian/ws/ubuntu/handles"
)

// forksDir holds a directory a fork, where the service mounts the fork's root dataset. It lasts
// over a reboot, as Incus starts a guest before the service runs, and a disk whose source is
// missing fails that start.
const forksDir = "/var/lib/ws/forks"

// mountinfo lists the mounts that the service sees, which a restart of the service keeps.
const mountinfo = "/proc/self/mountinfo"

// rootfs is the directory of a container's dataset that holds its root. An empty one under the
// mount point stands in for it while nothing is mounted there.
const rootfs = "rootfs"

// mounts holds a read-only mount of each fork's root on the host, from its create to its removal,
// running or stopped, and shows it in each ancestor. made is when this run mounted each, bound the
// start of each running ancestor that took a device of a mount, and pool is read once. going holds
// each fork from its Removing to its Removed, which no reconcile mounts again.
type mounts struct {
	s     *Service
	mu    sync.Mutex
	pool  string
	made  map[string]time.Time
	bound map[string]time.Time
	going map[string]bool
}

// mountsPart mounts a fork's root at its create, and unmounts it at its removal. Between the two,
// each ancestor holds a device of it.
func mountsPart(s *Service) Part {
	m := &mounts{s: s, made: map[string]time.Time{}, bound: map[string]time.Time{}, going: map[string]bool{}}
	return Part{Name: "mounts", Created: m.created, Removing: m.removing, Removed: m.removed,
		InstanceStarted: m.started, Reconcile: func(ctx context.Context, _ *Tree) error { return m.reconcile(ctx) },
		Drift: m.drift}
}

// mountDir is the directory of the fork's mount on the host.
func mountDir(name string) string { return filepath.Join(forksDir, name) }

// created drops the devices of the parent's forks that the copy took, so a fork sees none of its
// parent's or a sibling's. Then it mounts the fork's root and gives each ancestor its device.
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
	for _, dev := range forkDevices(all[at].Devices) {
		if err := m.detach(ctx, f.Name, dev); err != nil {
			return err
		}
	}
	if err := m.mount(ctx, f.Name); err != nil {
		return err
	}
	byName := instancesByName(all)
	for _, anc := range NewTree(all).Ancestors(f.Name) {
		if err := m.attach(ctx, byName[anc], f.Name, f.ID); err != nil {
			return err
		}
	}
	return nil
}

// removing takes the fork's device from each instance that holds it, then the mount, as an
// ancestor's bind of it would keep the dataset busy. A failed device keeps the mount.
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

// reconcile mounts each born fork's root that lacks its mount, as after a reboot, and brings the
// ancestors' devices in line. Then it unmounts and removes the directory of each name that no fork
// holds. It lists Incus under mu, so a create's mount is either in the list or not yet made.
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
			errs = append(errs, m.mount(ctx, i.Name))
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

// mount mounts the fork's dataset at its directory, then makes that mount read-only. ZFS refuses
// a second mount of a dataset whose read-only flag differs from Incus's own. So the dataset mounts
// as Incus does, and the bind takes ro, nosuid and nodev. A mount the service holds is kept.
func (m *mounts) mount(ctx context.Context, name string) error {
	dataset, err := m.dataset(ctx, name)
	if err != nil {
		return err
	}
	dir := mountDir(name)
	held, ro, err := m.held(dir, dataset)
	if err != nil || (held && ro) {
		return err
	}
	if !held {
		for _, d := range []struct {
			path string
			mode fs.FileMode
		}{{"/var/lib/ws", 0o755}, {forksDir, 0o700}, {dir, 0o755}, {filepath.Join(dir, rootfs), 0o755}} {
			if err := m.s.M.Mkdir(d.path, d.mode); err != nil && !errors.Is(err, fs.ErrExist) {
				return err
			}
		}
		if _, err := m.s.M.Run(ctx, "mount", "-t", "zfs", dataset, dir); err != nil {
			return fmt.Errorf("mount the root of the fork %s: %w", name, err)
		}
	}
	if _, err := m.s.M.Run(ctx, "mount", "-o", "remount,bind,ro,nosuid,nodev", dir); err != nil {
		_, uerr := m.s.M.Run(ctx, "umount", dir)
		return errors.Join(fmt.Errorf("make the mount of the fork %s read-only: %w", name, err), uerr)
	}
	m.made[name] = m.s.Now()
	m.unbind(name)
	return nil
}

// unmount takes the fork's mount down, then removes its directory. A mount or a directory already
// gone is no error. rmdir removes no file, so a mount that stayed loses nothing.
func (m *mounts) unmount(ctx context.Context, name string) error {
	dir := mountDir(name)
	delete(m.made, name)
	m.unbind(name)
	mounted, err := m.mounted(dir)
	if err != nil {
		return err
	}
	if mounted {
		if _, err := m.s.M.Run(ctx, "umount", dir); err != nil {
			return fmt.Errorf("unmount the root of the fork %s: %w", name, err)
		}
	}
	for _, p := range []string{filepath.Join(dir, rootfs), dir} {
		if _, err := m.s.M.Stat(p); errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if _, err := m.s.M.Run(ctx, "rmdir", "--", p); err != nil {
			return fmt.Errorf("remove the directory of the fork %s's mount: %w", name, err)
		}
	}
	return nil
}

// dataset is the fork's root dataset, POOL/containers/NAME, POOL the zpool under Incus's pool.
func (m *mounts) dataset(ctx context.Context, name string) (string, error) {
	if m.pool == "" {
		out, err := incus(ctx, m.s.M, editLimit, "storage", "get", handles.Pool, "zfs.pool_name")
		if err != nil {
			return "", err
		}
		if m.pool = strings.TrimSpace(string(out)); m.pool == "" {
			return "", fmt.Errorf("the storage pool %s names no zpool", handles.Pool)
		}
	}
	return m.pool + "/containers/" + name, nil
}

// mountLine is a line of mountinfo: the mount point, its own options, and the source.
type mountLine struct {
	dir, source string
	options     []string
}

// mountLines reads mountinfo. Each line is its ids, root, mount point and options, optional fields
// up to a lone "-", then the type, the source and the superblock's options.
func (m *mounts) mountLines() ([]mountLine, error) {
	data, err := m.s.M.ReadFile(mountinfo)
	if err != nil {
		return nil, err
	}
	var out []mountLine
	for line := range strings.Lines(string(data)) {
		f := strings.Fields(line)
		sep := slices.Index(f, "-")
		if sep < 6 || len(f) < sep+3 {
			continue
		}
		out = append(out, mountLine{dir: f[4], source: f[sep+2], options: strings.Split(f[5], ",")})
	}
	return out, nil
}

// held reports whether the dataset is mounted at dir, and whether that mount is read-only.
func (m *mounts) held(dir, dataset string) (held, ro bool, err error) {
	lines, err := m.mountLines()
	for _, l := range lines {
		if l.dir == dir && l.source == dataset {
			held, ro = true, ro || slices.Contains(l.options, "ro")
		}
	}
	return held, ro, err
}

// mounted reports whether anything is mounted at dir.
func (m *mounts) mounted(dir string) (bool, error) {
	lines, err := m.mountLines()
	return slices.ContainsFunc(lines, func(l mountLine) bool { return l.dir == dir }), err
}
