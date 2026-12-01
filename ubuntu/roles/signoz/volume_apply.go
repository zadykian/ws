package signoz

import (
	"context"
	"fmt"
	"strconv"
)

// create makes the image: its blocks taken from the root by fallocate, never sparse, and an ext4
// on it with no discard, which would punch the file hollow. mkfs zeroes the inode tables itself,
// as ext4 would later through the loop device, which punches them out. Where the file has no zero
// range, mkfs punches them too, so a second fallocate takes them back. A new file is renamed to
// the image, so that a run cut short leaves none without a filesystem.
type create struct {
	vol   volume
	bytes int64
}

func (c create) String() string {
	return fmt.Sprintf("make %s of %s, with ext4 on it", VolumeImage, size(c.bytes))
}

// Apply seeds data at 0750 for ClickHouse's user, which mkfs copies into the filesystem, so that
// the bind's source exists from the first mount.
func (c create) Apply(ctx context.Context) error {
	seed, fresh := VolumeImage+".seed", VolumeImage+".new"
	steps := [][]string{
		{"mkdir", "-p", "-m", "0700", VolumeDir},
		{"rm", "-rf", "--", seed, fresh},
		{"mkdir", "-m", "0755", seed},
		{"mkdir", "-m", "0750", seed + "/data"},
		{"chown", fmt.Sprintf("%d:%d", clickhouseID, clickhouseID), seed + "/data"},
		{"install", "-m", "0600", "/dev/null", fresh},
		{"fallocate", "-l", strconv.FormatInt(c.bytes, 10), fresh},
		{"mkfs.ext4", "-q", "-m", "0", "-E", "nodiscard,lazy_itable_init=0", "-L", "ws-clickhouse", "-d", seed, fresh},
		{"fallocate", "-l", strconv.FormatInt(c.bytes, 10), fresh},
		{"mv", "-T", "--", fresh, VolumeImage},
		{"rm", "-rf", "--", seed},
	}
	for _, s := range steps {
		if _, err := c.vol.m.RunRoot(ctx, s[0], s[1:]...); err != nil {
			return fmt.Errorf("%s: %w", s[0], err)
		}
	}
	return nil
}

// grow takes the image to bytes. A mounted image grows online: the loop device reads the new
// size, and resize2fs takes the filesystem to it. An unmounted one is checked first, as resize2fs
// asks. A last fallocate takes back the blocks that the new groups' tables left.
type grow struct {
	vol   volume
	bytes int64
	dev   string
}

func (g grow) String() string {
	return fmt.Sprintf("grow %s to %s", VolumeImage, size(g.bytes))
}

func (g grow) Apply(ctx context.Context) error {
	if _, err := g.vol.m.RunRoot(ctx, "fallocate", "-l", strconv.FormatInt(g.bytes, 10), VolumeImage); err != nil {
		return fmt.Errorf("fallocate: %w", err)
	}
	if g.dev != "" {
		if err := (resize{g.vol, g.dev}).Apply(ctx); err != nil {
			return err
		}
	} else {
		for _, s := range [][]string{{"e2fsck", "-f", "-p", VolumeImage}, {"resize2fs", VolumeImage}} {
			if _, err := g.vol.m.RunRoot(ctx, s[0], s[1:]...); err != nil {
				return fmt.Errorf("%s: %w", s[0], err)
			}
		}
	}
	if _, err := g.vol.m.RunRoot(ctx, "fallocate", "-l", strconv.FormatInt(g.bytes, 10), VolumeImage); err != nil {
		return fmt.Errorf("fallocate: %w", err)
	}
	return nil
}

// resize makes the loop device and the filesystem as large as the image file, online.
type resize struct {
	vol volume
	dev string
}

func (r resize) String() string {
	return "take " + r.dev + " and the ext4 on it to the size of " + VolumeImage
}

func (r resize) Apply(ctx context.Context) error {
	for _, s := range [][]string{{"losetup", "-c", r.dev}, {"resize2fs", r.dev}} {
		if _, err := r.vol.m.RunRoot(ctx, s[0], s[1:]...); err != nil {
			return fmt.Errorf("%s: %w", s[0], err)
		}
	}
	return nil
}

// data makes ClickHouse's directory of the volume, or sets its owner and mode, where they differ.
type data struct {
	vol     volume
	missing bool
}

func (data) String() string {
	return fmt.Sprintf("set %s to %d:%d at 0750", VolumeData, clickhouseID, clickhouseID)
}

func (d data) Apply(context.Context) error {
	if d.missing {
		if err := d.vol.m.Mkdir(VolumeData, 0o750); err != nil {
			return err
		}
	}
	if err := d.vol.m.Chmod(VolumeData, 0o750); err != nil {
		return err
	}
	return d.vol.m.Chown(VolumeData, clickhouseID, clickhouseID)
}
