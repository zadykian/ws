// Package incus is the incus role's own steps: the objects that its units make through the
// package object, once Incus's packages are in.
package incus

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"strconv"
	"strings"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/ubuntu/handles"
	"github.com/zadykian/ws/ubuntu/roles/incus/object"
	"github.com/zadykian/ws/ubuntu/values"
)

// PoolName is the one storage pool that the guests take their disks from.
const PoolName = handles.Pool

var poolKind = object.Kind{
	Noun:   "storage pool",
	List:   []string{"storage", "list"},
	Create: []string{"storage", "create", object.NameArg},
	Edit:   []string{"storage", "edit", object.NameArg},
	Keys:   []string{"description", "config"},
}

// Pool is the ZFS pool on source, which PoolSource gives: ws-pool beside root, or a device that
// WS_INCUS_POOL_SOURCE names, as a cloud VM's attached volume. Incus never moves a pool, and ZFS's
// create wipes the device, so a pool on another device is refused, not remade. Its volumes count a
// quota by refquota, so that the snapshots stay out of a guest's disk quota. They reserve it too,
// so that no guest's snapshots take another's space. A restore of an older snapshot drops the
// newer ones, as ZFS restores the latest alone, and Incus refuses it past a younger fork.
func Pool(m effect.Machine, source string) object.Object {
	return object.Object{
		M: m, Kind: poolKind, Name: PoolName, Args: []string{"zfs"},
		Want: map[string]any{"description": "ws's pool", "config": map[string]any{
			"volume.zfs.use_refquota": "true", "volume.zfs.reserve_space": "true",
			"volume.zfs.remove_snapshots": "true",
		}},
		First: map[string]any{"config": map[string]any{"source": source}},
		OnCreate: func() error {
			info, err := m.Stat(source)
			if errors.Is(err, fs.ErrNotExist) || err == nil && info.Mode == 0 {
				return fmt.Errorf("the pool's device %s is missing: set WS_INCUS_POOL_SOURCE to a device, "+
					"or unset it and run ws ubuntu host incus lvm", source)
			}
			return err
		},
		Check: func(have map[string]any) error { return sameDevice(have, source) },
	}
}

// PoolSource is the pool's device: WS_INCUS_POOL_SOURCE's where set, else ws-pool in root's group,
// whether it exists yet or not. So a fresh host's plan holds the pool's create beside ws-pool's.
func PoolSource(ctx context.Context, m effect.Machine, v values.Incus) (string, error) {
	if v.PoolSource != "" {
		return v.PoolSource, nil
	}
	_, root, _, err := rootVolume(ctx, m)
	if err != nil {
		return "", err
	}
	return poolVolumePath(root.Group), nil
}

// poolVolumePath is the path of ws-pool in the group.
func poolVolumePath(group string) string { return "/dev/" + group + "/" + PoolVolume }

// sameDevice compares the device that a pool was made on with want. ZFS's create sets the pool's
// source to its name and keeps the device in volatile.initial_source. So that key is the one to
// read, and source the fallback for a driver that keeps none.
func sameDevice(have map[string]any, want string) error {
	config, _ := have["config"].(map[string]any)
	got, ok := config["volatile.initial_source"].(string)
	if !ok {
		got, _ = config["source"].(string)
	}
	if got != want {
		return fmt.Errorf("the pool sits on %q, not %q, and Incus moves no pool: set WS_INCUS_POOL_SOURCE to it, or destroy the pool by hand", got, want)
	}
	return nil
}

// PoolBytes is the pool's size in bytes, as zpool lists it. It holds still for one device, where
// Incus's total drifts with ZFS's metadata, so a share of it gives the same bytes at each run.
func PoolBytes(ctx context.Context, m effect.Machine) (int64, error) {
	out, err := m.Run(ctx, "zpool", "list", "-H", "-p", "-o", "size", handles.Pool)
	if err != nil {
		return 0, fmt.Errorf("the pool %s: %w", handles.Pool, err)
	}
	n, err := strconv.ParseInt(strings.TrimSpace(string(out)), 10, 64)
	if err != nil || n <= 0 {
		return 0, fmt.Errorf("the pool %s: zpool lists its size as %q, not a byte count", handles.Pool, strings.TrimSpace(string(out)))
	}
	return n, nil
}

// PoolFree is the pool's root dataset's available bytes, and the pool's size less what its
// datasets reserve. A dataset counts the larger of its reservation and its refreservation, as one
// covers the other, so a volume with both counts once. zpool's FREE is not read, as it counts the
// reserved space free. unreserved is 0 or less where the reservations take the pool whole.
func PoolFree(ctx context.Context, m effect.Machine) (avail, unreserved int64, err error) {
	size, err := PoolBytes(ctx, m)
	if err != nil {
		return 0, 0, err
	}
	out, err := m.Run(ctx, "zfs", "get", "-Hp", "-o", "value", "available", handles.Pool)
	if err != nil {
		return 0, 0, fmt.Errorf("the pool %s: %w", handles.Pool, err)
	}
	if avail, err = zfsBytes(string(out)); err != nil {
		return 0, 0, fmt.Errorf("the pool %s's available: %w", handles.Pool, err)
	}
	out, err = m.Run(ctx, "zfs", "list", "-Hp", "-r", "-t", "filesystem,volume", "-o", "reservation,refreservation", handles.Pool)
	if err != nil {
		return 0, 0, fmt.Errorf("the pool %s: %w", handles.Pool, err)
	}
	var reserved int64
	for line := range strings.Lines(string(out)) {
		res, refres, ok := strings.Cut(strings.TrimSpace(line), "\t")
		a, aerr := zfsBytes(res)
		b, berr := zfsBytes(refres)
		if !ok || aerr != nil || berr != nil {
			return 0, 0, fmt.Errorf("the pool %s: zfs lists the reservations %q, not two byte counts", handles.Pool, strings.TrimSpace(line))
		}
		reserved += max(a, b)
	}
	return avail, size - reserved, nil
}

// zfsBytes reads a byte count of zfs's -p output, where none is 0.
func zfsBytes(s string) (int64, error) {
	if s = strings.TrimSpace(s); s == "none" || s == "-" {
		return 0, nil
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil || n < 0 {
		return 0, fmt.Errorf("%q is not a byte count", s)
	}
	return n, nil
}
