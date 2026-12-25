package cli

import (
	"context"
	"fmt"
	"path"
	"strings"

	"github.com/zadykian/ws/engine/core/effect"
)

// volume is a mounted volume, by diskutil's name of its partition, as disk4s1.
type volume struct {
	id, mount string
	size      int64
}

// cidata refuses a path that is not the top of a FAT volume labelled CIDATA. cloud-init's NoCloud
// reads its user-data from the root of such a volume, vfat or iso9660 alone, and a Mac writes
// vfat.
func cidata(ctx context.Context, m effect.Machine, at string) (volume, error) {
	v, label, err := cidataVolume(ctx, m, at)
	if err != nil {
		return volume{}, err
	}
	if v.mount != path.Clean(at) {
		return volume{}, fmt.Errorf("%s is inside volume %s: pass its top, %s", at, label, v.mount)
	}
	return v, nil
}

// cidataVolume returns the FAT volume labelled CIDATA that holds the path at, or that at names as
// disk4s1, with its label as the disk spells it.
func cidataVolume(ctx context.Context, m effect.Machine, at string) (volume, string, error) {
	const fix = "erase it as MS-DOS (FAT) named CIDATA, or make a stick by ws macos servers stick"
	out, err := m.Run(ctx, "diskutil", "info", "-plist", at)
	if err != nil {
		return volume{}, "", fmt.Errorf("%s is not a FAT volume labelled CIDATA, which the installer reads its answers "+
			"from: diskutil: %w: %s", at, err, fix)
	}
	info, err := plistTop(out)
	if err != nil {
		return volume{}, "", fmt.Errorf("cannot read diskutil's answer for %s: %w", at, err)
	}
	label := info.at("VolumeName").Text
	if info.at("FilesystemType").Text != "msdos" || !strings.EqualFold(label, "CIDATA") {
		return volume{}, "", fmt.Errorf("%s is not a FAT volume labelled CIDATA, which the installer reads its answers "+
			"from: %s", at, fix)
	}
	return volume{id: info.at("DeviceIdentifier").Text, mount: info.at("MountPoint").Text,
		size: info.at("Size").number()}, label, nil
}
