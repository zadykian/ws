package signoz

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"strconv"
	"strings"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/mounttable"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/engine/core/step"
	"github.com/zadykian/ws/ubuntu/rootdisk"
	"github.com/zadykian/ws/ubuntu/values"
)

// The volume's paths. The mount unit names VolumeImage and VolumeMount. VolumeData exists on the
// volume alone. Unmounted, nothing stands there: a container that binds it fails to start and never
// writes to the root.
const (
	VolumeDir   = "/var/lib/ws/signoz"
	VolumeImage = VolumeDir + "/clickhouse.img"
	VolumeMount = VolumeDir + "/clickhouse"
	VolumeData  = VolumeMount + "/data"
)

const (
	gib = 1 << 30
	// group is ext4's block group at its blocks of 4 KiB. mkfs and resize2fs leave out a last group
	// too small for its own tables, and the filesystem then stays short of the file.
	group = 128 << 20
	// clickhouseID is the user and the group that ClickHouse's image runs the server as.
	clickhouseID = 101
	// rootMarginPercent is the share of the root that stays free after the image takes its blocks.
	rootMarginPercent = 10
	// ungrownPercent is the image's share of the root where the incus role grows no root.
	ungrownPercent = 25
)

// Volume returns the step of ws ubuntu host signoz volume, the ext4 image of ClickHouse's data.
// Its size is fixed by v, and its blocks come from the root at once. rootGrown reports whether the
// incus role grows root to 2B, as it does where WS_INCUS_POOL_SOURCE is unset. Where nothing is
// mounted, the step plans nothing past the image: the mount unit mounts it next.
func Volume(v values.Signoz, rootGrown bool, m effect.Machine) []step.Step {
	return []step.Step{resource.Group{Title: "signoz volume", Parts: []resource.Resource{volume{m: m, v: v, rootGrown: rootGrown}}}}
}

type volume struct {
	m         effect.Machine
	v         values.Signoz
	rootGrown bool
}

// Plan makes a missing image, grows a smaller one and refuses a larger one. A mounted image
// keeps data's owner, and a filesystem as large as the file.
func (vol volume) Plan(ctx context.Context) ([]resource.Change, error) {
	if _, err := vol.m.Stat("/dev/loop-control"); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, errors.New("a host in a container cannot mount ClickHouse's volume: run the host on a VM or bare metal")
		}
		return nil, err
	}
	root, err := vol.root(ctx)
	if err != nil {
		return nil, err
	}
	wanted, err := vol.wanted(ctx, root)
	if err != nil {
		return nil, err
	}
	have, err := vol.imageSize(ctx)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		if err := root.fits(wanted, 0); err != nil {
			return nil, err
		}
		return []resource.Change{create{vol, wanted}}, nil
	case err != nil:
		return nil, err
	case have > wanted:
		return nil, fmt.Errorf("the image %s is %s, over its cap of %s: shrink it by hand (ubuntu/runbook.md#signozs-volume), "+
			"or raise the smaller of WS_SIGNOZ_STORAGE_CAP_GIB and WS_SIGNOZ_STORAGE_CAP_DISK_PERCENT's share", VolumeImage, size(have), size(wanted))
	case have < wanted:
		if err := root.fits(wanted-have, have); err != nil {
			return nil, err
		}
		dev, err := vol.mountedOn()
		return []resource.Change{grow{vol, wanted, dev}}, err
	}
	return vol.planMounted(ctx, have)
}

// planMounted plans data's owner and the filesystem's size for an image of the wanted size.
func (vol volume) planMounted(ctx context.Context, want int64) ([]resource.Change, error) {
	dev, err := vol.mountedOn()
	if err != nil || dev == "" {
		return nil, err
	}
	var changes []resource.Change
	info, err := vol.m.Stat(VolumeData)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		changes = append(changes, data{vol, true})
	case err != nil:
		return nil, err
	case !info.Mode.IsDir() || info.Mode.Perm() != 0o750 || info.UID != clickhouseID || info.GID != clickhouseID:
		changes = append(changes, data{vol, false})
	}
	loop, err := vol.loopSize(ctx, dev)
	if err != nil {
		return nil, err
	}
	fsBytes, err := vol.ext4Size(ctx, dev)
	if err != nil {
		return nil, err
	}
	if loop != want || fsBytes != want {
		changes = append(changes, resize{vol, dev})
	}
	return changes, nil
}

// wanted is the smaller of the GiB value and a share, in whole block groups. The share is the
// percent of root's size where one is set, or else a quarter of a root that never grew. Otherwise,
// it takes B of root's drive: the half of root's volume that the incus role keeps for the image.
func (vol volume) wanted(ctx context.Context, r rootFS) (int64, error) {
	percent := vol.v.StorageCapDiskPercent
	if percent == 0 && !vol.rootGrown {
		percent = ungrownPercent
	}
	share := r.total * int64(percent) / 100
	if percent == 0 {
		drive, err := rootdisk.Find(ctx, vol.m)
		if err != nil {
			return 0, fmt.Errorf("%w: set WS_SIGNOZ_STORAGE_CAP_DISK_PERCENT, which reads the root's filesystem alone", err)
		}
		share = rootdisk.Budget(drive.Size)
	}
	return min(int64(vol.v.StorageCapGiB)*gib, share) / group * group, nil
}

// mountedOn returns the loop device that holds VolumeMount, or "" where nothing is mounted there.
// It reads the kernel's mount table, so that an error is no sign of an unmounted volume.
func (vol volume) mountedOn() (string, error) {
	table, err := vol.m.ReadFile("/proc/self/mountinfo")
	if err != nil {
		return "", err
	}
	for _, mnt := range mounttable.Parse(string(table)) {
		if mnt.Point == VolumeMount {
			return mnt.Source, nil
		}
	}
	return "", nil
}

// imageSize returns the image's size in bytes, or fs.ErrNotExist.
func (vol volume) imageSize(ctx context.Context) (int64, error) {
	if _, err := vol.m.Stat(VolumeImage); err != nil {
		return 0, err
	}
	return vol.number(ctx, "stat", "-c", "%s", VolumeImage)
}

// loopSize returns the loop device's size in bytes.
func (vol volume) loopSize(ctx context.Context, dev string) (int64, error) {
	return vol.number(ctx, "blockdev", "--getsize64", dev)
}

// ext4Size returns the filesystem's size in bytes: its blocks, as dumpe2fs counts them, of the
// size it says. Not statfs, which leaves out the filesystem's own blocks.
func (vol volume) ext4Size(ctx context.Context, dev string) (int64, error) {
	out, err := vol.m.RunRoot(ctx, "dumpe2fs", "-h", dev)
	if err != nil {
		return 0, err
	}
	var blocks, each int64
	for line := range bytes.Lines(out) {
		key, val, _ := strings.Cut(string(line), ":")
		n, _ := strconv.ParseInt(strings.TrimSpace(val), 10, 64)
		switch key {
		case "Block count":
			blocks = n
		case "Block size":
			each = n
		}
	}
	if blocks == 0 || each == 0 {
		return 0, fmt.Errorf("dumpe2fs -h %s names no block count or size", dev)
	}
	return blocks * each, nil
}

// number runs a command that prints one integer.
func (vol volume) number(ctx context.Context, name string, args ...string) (int64, error) {
	out, err := vol.m.RunRoot(ctx, name, args...)
	if err != nil {
		return 0, err
	}
	n, err := strconv.ParseInt(strings.TrimSpace(string(out)), 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%s %s: %w", name, strings.Join(args, " "), err)
	}
	return n, nil
}

// size writes n in GiB, as a message to the maintainer reads best.
func size(n int64) string { return fmt.Sprintf("%.1f GiB", float64(n)/gib) }
