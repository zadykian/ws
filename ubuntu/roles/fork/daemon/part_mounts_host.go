package daemon

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"

	"github.com/zadykian/ws/engine/core/mounttable"
	"github.com/zadykian/ws/ubuntu/handles"
)

// during runs give while the host holds the fork's root at its directory, read-only. A running
// instance binds a disk's source as it takes the device, so give adds the fork's devices. The
// mount then goes, as Incus's next mount of the volume would take it down. One that Incus took
// down meanwhile, as at the fork's own start, may leave a bind of the empty rootfs. So give runs
// again over a new mount, its again true, a bounded number of times.
func (m *mounts) during(ctx context.Context, name string, give func(again bool) error) error {
	for try := range 3 {
		table, err := m.mountLines(mountinfo)
		if err != nil {
			return err
		}
		if err := m.mount(ctx, table, name); err != nil {
			return err
		}
		err = give(try > 0)
		fell, uerr := m.release(ctx, name)
		if err != nil || uerr != nil || !fell {
			return errors.Join(err, uerr)
		}
	}
	return fmt.Errorf("the mount of the fork %s's root went down at each of three tries", name)
}

// release takes down the mount that stood over a give, and reports whether it fell before.
func (m *mounts) release(ctx context.Context, name string) (fell bool, err error) {
	_, uerr := m.s.M.Run(ctx, "umount", mountDir(name))
	if uerr == nil {
		return false, nil
	}
	table, err := m.mountLines(mountinfo)
	if err != nil || mounted(table, mountDir(name)) {
		return false, errors.Join(fmt.Errorf("unmount the root of the fork %s: %w", name, uerr), err)
	}
	return true, nil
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
// as Incus does, and the bind takes ro, nosuid and nodev. A mount that the host's table holds there
// is kept.
func (m *mounts) mount(ctx context.Context, table []mounttable.Mount, name string) error {
	dataset, err := m.dataset(ctx, name)
	if err != nil {
		return err
	}
	dir := mountDir(name)
	held, ro := mountOf(table, dir, dataset)
	if held && ro {
		return nil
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

// down takes the fork's mount down where the host's table holds one.
func (m *mounts) down(ctx context.Context, table []mounttable.Mount, name string) error {
	if !mounted(table, mountDir(name)) {
		return nil
	}
	if _, err := m.s.M.Run(ctx, "umount", mountDir(name)); err != nil {
		return fmt.Errorf("unmount the root of the fork %s: %w", name, err)
	}
	return nil
}

// unmount takes the fork's mount down, then removes its directory. A mount or a directory already
// gone is no error. rmdir removes no file, so a mount that stayed loses nothing.
func (m *mounts) unmount(ctx context.Context, table []mounttable.Mount, name string) error {
	if err := m.down(ctx, table, name); err != nil {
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

// mountLines reads a mountinfo file, capped by ReadHomeFile as a guest writes its own.
func (m *mounts) mountLines(path string) ([]mounttable.Mount, error) {
	data, _, err := m.s.M.ReadHomeFile(filepath.Dir(path), path)
	if err != nil {
		return nil, err
	}
	return mounttable.Parse(string(data)), nil
}

// mountOf reports whether the table holds the dataset at dir, and whether that mount is read-only.
func mountOf(table []mounttable.Mount, dir, dataset string) (held, ro bool) {
	for _, l := range table {
		if l.Point == dir && l.Source == dataset {
			held, ro = true, ro || slices.Contains(l.Options, "ro")
		}
	}
	return held, ro
}

func mounted(table []mounttable.Mount, dir string) bool {
	return slices.ContainsFunc(table, func(l mounttable.Mount) bool { return l.Point == dir })
}
