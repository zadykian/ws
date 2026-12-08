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

	"github.com/zadykian/ws/ubuntu/handles"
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

// mountDir is the directory of the fork's mount on the host.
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
	for _, dev := range forkDevices(all[at].Devices) {
		if err := m.detach(ctx, f.Name, dev); err != nil {
			return err
		}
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
// the dataset busy. Then it takes a mount that stayed, and the directory. A failed device keeps both.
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

// during runs give while the host holds the fork's root at its directory, read-only. A running
// instance binds a disk's source as it takes the device, so give adds the fork's devices. The
// mount then goes, as Incus's next mount of the volume would take it down. One that Incus took
// down meanwhile, as at the fork's own start, may leave a bind of the empty rootfs. So give runs
// again over a new mount, its again true, up to three times.
func (m *mounts) during(ctx context.Context, name string, give func(again bool) error) error {
	for try := range 3 {
		if err := m.mount(ctx, name); err != nil {
			return err
		}
		err := give(try > 0)
		_, uerr := m.s.M.Run(ctx, "umount", mountDir(name))
		if uerr == nil {
			return err
		}
		if still, merr := m.mounted(mountDir(name)); merr != nil || still {
			return errors.Join(err, fmt.Errorf("unmount the root of the fork %s: %w", name, uerr), merr)
		}
		if err != nil {
			return err
		}
	}
	return fmt.Errorf("the mount of the fork %s's root went down at each of three tries", name)
}

// dirs makes the fork's directory and the empty rootfs in it, which a device names as its source.
func (m *mounts) dirs(name string) error {
	dir := mountDir(name)
	for _, d := range []struct {
		path string
		mode fs.FileMode
	}{{"/var/lib/ws", 0o755}, {forksDir, 0o700}, {dir, 0o755}, {filepath.Join(dir, rootfs), 0o755}} {
		if err := m.s.M.Mkdir(d.path, d.mode); err != nil && !errors.Is(err, fs.ErrExist) {
			return err
		}
	}
	return nil
}

// mount mounts the fork's dataset at its directory, then makes that mount read-only. ZFS refuses
// a second mount of a dataset whose read-only flag differs from Incus's own. So the dataset mounts
// as Incus does, and the bind takes ro, nosuid and nodev. A mount that stayed there is kept.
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
		if err := m.dirs(name); err != nil {
			return err
		}
		if _, err := m.s.M.Run(ctx, "mount", "-t", "zfs", dataset, dir); err != nil {
			return fmt.Errorf("mount the root of the fork %s: %w", name, err)
		}
	}
	if _, err := m.s.M.Run(ctx, "mount", "-o", "remount,bind,ro,nosuid,nodev", dir); err != nil {
		_, uerr := m.s.M.Run(ctx, "umount", dir)
		return errors.Join(fmt.Errorf("make the mount of the fork %s read-only: %w", name, err), uerr)
	}
	return nil
}

// down takes the fork's mount down where one stands.
func (m *mounts) down(ctx context.Context, name string) error {
	if mounted, err := m.mounted(mountDir(name)); err != nil || !mounted {
		return err
	}
	if _, err := m.s.M.Run(ctx, "umount", mountDir(name)); err != nil {
		return fmt.Errorf("unmount the root of the fork %s: %w", name, err)
	}
	return nil
}

// unmount takes the fork's mount down, then removes its directory. A mount or a directory already
// gone is no error. rmdir removes no file, so a mount that stayed loses nothing.
func (m *mounts) unmount(ctx context.Context, name string) error {
	if err := m.down(ctx, name); err != nil {
		return err
	}
	for _, p := range []string{filepath.Join(mountDir(name), rootfs), mountDir(name)} {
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

// mountLines reads a mountinfo file, capped by ReadHomeFile as a guest writes its own. Each line
// is its ids, root, mount point and options, optional fields up to a lone "-", then the type, the
// source and the superblock's options.
func (m *mounts) mountLines(path string) ([]mountLine, error) {
	data, _, err := m.s.M.ReadHomeFile(filepath.Dir(path), path)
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
	lines, err := m.mountLines(mountinfo)
	for _, l := range lines {
		if l.dir == dir && l.source == dataset {
			held, ro = true, ro || slices.Contains(l.options, "ro")
		}
	}
	return held, ro, err
}

// mounted reports whether anything is mounted at dir.
func (m *mounts) mounted(dir string) (bool, error) {
	lines, err := m.mountLines(mountinfo)
	return slices.ContainsFunc(lines, func(l mountLine) bool { return l.dir == dir }), err
}
