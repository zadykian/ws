package incus

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/ubuntu/rootdisk"
)

// PoolVolume is the LVM volume beside root, in root's group, that the pool takes where
// WS_INCUS_POOL_SOURCE is unset.
const PoolVolume = "ws-pool"

const (
	gib = int64(1) << 30
	// minPool is the least that ws-pool takes: a group with less free has room for no guest.
	minPool = gib
)

// LVM is the step of ws ubuntu host incus lvm. It grows root's volume and its ext4 to twice B of
// rootdisk.Budget, then makes ws-pool of the rest of root's group. Root is never shrunk: one over
// 2B stays, as ZFS never gives back its device. Once ws-pool exists, it changes nothing.
func LVM(m effect.Machine) resource.Resource { return lvm{m: m} }

type lvm struct{ m effect.Machine }

// volume is a row of lvs's report. LVM's JSON writes each number as a string.
type volume struct {
	Group string `json:"vg_name"`
	Name  string `json:"lv_name"`
	Size  string `json:"lv_size"`
	Major string `json:"lv_kernel_major"`
	Minor string `json:"lv_kernel_minor"`
}

// group is a row of vgs's report.
type group struct {
	PVs  string `json:"pv_count"`
	Free string `json:"vg_free"`
}

// rootVolume returns the drive under root, root's volume and every volume that lvs lists. It
// refuses a root on no LVM volume, as a pool beside it needs one.
func rootVolume(ctx context.Context, m effect.Machine) (rootdisk.Drive, volume, []volume, error) {
	drive, err := rootdisk.Find(ctx, m)
	if err != nil {
		return drive, volume{}, nil, fmt.Errorf("%w: set WS_INCUS_POOL_SOURCE to a partition or a disk", err)
	}
	if !drive.LVM {
		return drive, volume{}, nil, fmt.Errorf("root is %s, on no LVM volume: reinstall with the installer's LVM layout, "+
			"or set WS_INCUS_POOL_SOURCE to a partition or a disk", drive.Device)
	}
	var all []volume
	if err := report(ctx, m, "lv", &all, "lvs", "-o", "vg_name,lv_name,lv_size,lv_kernel_major,lv_kernel_minor"); err != nil {
		return drive, volume{}, nil, err
	}
	i := slices.IndexFunc(all, func(v volume) bool { return v.Major+":"+v.Minor == drive.Dev })
	if i < 0 {
		return drive, volume{}, nil, fmt.Errorf("lvs lists no volume of root's device %s (%s)", drive.Device, drive.Dev)
	}
	return drive, all[i], all, nil
}

// report runs an LVM command of JSON output in bytes and decodes the rows of its report's key.
func report(ctx context.Context, m effect.Machine, key string, rows any, name string, args ...string) error {
	out, err := m.RunRoot(ctx, name, append([]string{"--reportformat", "json", "--units", "b", "--nosuffix"}, args...)...)
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	var r struct {
		Report []map[string]json.RawMessage `json:"report"`
	}
	if err := json.Unmarshal(out, &r); err != nil {
		return fmt.Errorf("%s's report: %w", name, err)
	}
	if len(r.Report) != 1 {
		return fmt.Errorf("%s gives %d reports, not one", name, len(r.Report))
	}
	if err := json.Unmarshal(r.Report[0][key], rows); err != nil {
		return fmt.Errorf("%s's report: %w", name, err)
	}
	return nil
}

// Plan reads root's volume and group, then plans root's growth and ws-pool. It refuses a pool that
// Incus holds on another device before any change, as the pool's unit would refuse it after. It
// refuses a group over two drives, a root that is not ext4 where it would grow, and a group too
// full for ws-pool.
func (l lvm) Plan(ctx context.Context) ([]resource.Change, error) {
	drive, root, all, err := rootVolume(ctx, l.m)
	if err != nil {
		return nil, err
	}
	source := poolVolumePath(root.Group)
	pool, found, err := Pool(l.m, source).Read(ctx)
	if err != nil {
		return nil, err
	}
	if found {
		if err := sameDevice(pool, source); err != nil {
			return nil, fmt.Errorf("the storage pool %s: %w", PoolName, err)
		}
	}
	if slices.ContainsFunc(all, func(v volume) bool { return v.Group == root.Group && v.Name == PoolVolume }) {
		return nil, nil
	}
	var groups []group
	if err := report(ctx, l.m, "vg", &groups, "vgs", "-o", "pv_count,vg_free", root.Group); err != nil {
		return nil, err
	}
	if len(groups) != 1 {
		return nil, fmt.Errorf("vgs lists %d groups of the name %s", len(groups), root.Group)
	}
	if groups[0].PVs != "1" {
		return nil, fmt.Errorf("root's group %s spans %s physical volumes: ws sizes one; set WS_INCUS_POOL_SOURCE", root.Group, groups[0].PVs)
	}
	have, err1 := strconv.ParseInt(root.Size, 10, 64)
	free, err2 := strconv.ParseInt(groups[0].Free, 10, 64)
	if err1 != nil || err2 != nil {
		return nil, fmt.Errorf("lvs or vgs gives no size in bytes: %q, %q", root.Size, groups[0].Free)
	}
	want := 2 * rootdisk.Budget(drive.Size)
	var changes []resource.Change
	switch {
	case have < want && drive.FS != "ext4":
		return nil, fmt.Errorf("root is %s, not ext4: grow it to %s by hand, then run again", drive.FS, gibText(want))
	case have < want:
		free -= want - have
		changes = append(changes, growRoot{m: l.m, volume: root, from: have, to: want})
	case drive.FS == "ext4":
		short, err := ext4Short(ctx, l.m, drive.Device, have)
		if err != nil {
			return nil, err
		}
		if short {
			changes = append(changes, fitExt4{m: l.m, dev: drive.Device, size: have})
		}
	}
	if free < minPool {
		return nil, fmt.Errorf("root's group %s keeps %s free for ws-pool once root is %s, under 1 GiB: "+
			"free space in it, or set WS_INCUS_POOL_SOURCE", root.Group, gibText(max(free, 0)), gibText(max(have, want)))
	}
	return append(changes, makePool{m: l.m, group: root.Group, size: free}), nil
}

// ext4Short reports whether the ext4 on dev falls short of its volume of size bytes by a block
// group or more. A run cut between lvextend's two parts leaves that, and ext4's own rounding less.
func ext4Short(ctx context.Context, m effect.Machine, dev string, size int64) (bool, error) {
	out, err := m.RunRoot(ctx, "dumpe2fs", "-h", dev)
	if err != nil {
		return false, fmt.Errorf("dumpe2fs: %w", err)
	}
	fields := map[string]int64{}
	for line := range bytes.Lines(out) {
		key, val, _ := strings.Cut(string(line), ":")
		if n, err := strconv.ParseInt(strings.TrimSpace(val), 10, 64); err == nil {
			fields[key] = n
		}
	}
	blocks, each, perGroup := fields["Block count"], fields["Block size"], fields["Blocks per group"]
	if blocks == 0 || each == 0 || perGroup == 0 {
		return false, fmt.Errorf("dumpe2fs -h %s names no block count, block size or blocks per group", dev)
	}
	return size-blocks*each >= perGroup*each, nil
}

// growRoot grows root's volume and its ext4 online, by one lvextend.
type growRoot struct {
	m        effect.Machine
	volume   volume
	from, to int64
}

func (g growRoot) String() string {
	return fmt.Sprintf("grow root's volume %s/%s and its ext4 from %s to %s", g.volume.Group, g.volume.Name, gibText(g.from), gibText(g.to))
}

func (g growRoot) Apply(ctx context.Context) error {
	_, err := g.m.RunRoot(ctx, "lvextend", "-r", "-L", strconv.FormatInt(g.to, 10)+"b", g.volume.Group+"/"+g.volume.Name)
	return err
}

// fitExt4 grows root's ext4 online to its volume.
type fitExt4 struct {
	m    effect.Machine
	dev  string
	size int64
}

func (f fitExt4) String() string {
	return fmt.Sprintf("grow root's ext4 on %s to its volume's %s", f.dev, gibText(f.size))
}

func (f fitExt4) Apply(ctx context.Context) error {
	_, err := f.m.RunRoot(ctx, "resize2fs", f.dev)
	return err
}

// makePool makes ws-pool of every free extent of the group. -y answers lvcreate's question of an
// old signature on the extents, which it wipes.
type makePool struct {
	m     effect.Machine
	group string
	size  int64
}

func (p makePool) String() string {
	return fmt.Sprintf("make the LVM volume %s of %s, the free rest of %s", PoolVolume, gibText(p.size), p.group)
}

func (p makePool) Apply(ctx context.Context) error {
	_, err := p.m.RunRoot(ctx, "lvcreate", "-y", "-n", PoolVolume, "-l", "100%FREE", p.group)
	return err
}

// gibText writes n in GiB, as a message reads best.
func gibText(n int64) string { return fmt.Sprintf("%.1f GiB", float64(n)/float64(gib)) }
