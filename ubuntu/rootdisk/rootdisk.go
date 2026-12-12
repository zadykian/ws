// Package rootdisk finds the drive that holds root. The incus role sizes root and the pool's volume
// on it, and signoz's volume takes a share of it. So the package is the side's, of no role.
package rootdisk

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/mounttable"
)

const (
	gib = int64(1) << 30
	// BudgetCap is the most that Budget gives.
	BudgetCap = 256 * gib
	// depth bounds the walk from root's device up to its disk, so that a loop in lsblk's parents
	// fails the walk rather than hanging it.
	depth = 16
)

// Drive is the whole disk under root, and root's own device on it.
type Drive struct {
	// Disk is the disk's path, as /dev/nvme1n1, and Size its bytes.
	Disk string
	Size int64
	// Device is root's device path, as lsblk names it, Dev its number, "MAJ:MIN", and FS the type
	// of root's filesystem.
	Device, Dev, FS string
	// LVM reports whether root is an LVM volume.
	LVM bool
}

// Budget is B, the host's share of a drive of size bytes: an eighth of it up to BudgetCap. Whole
// GiB divide by LVM's extents and ext4's groups. Root takes 2B, B for the host and B for
// SigNoz's image, and the pool the rest: a 4 TB drive keeps 512 GiB for root.
func Budget(size int64) int64 {
	return min(BudgetCap, size/8) / gib * gib
}

// block is a row of lsblk's list. A device with two parents, as an LVM volume over two physical
// volumes, has a row for each.
type block struct {
	Name   string `json:"name"`
	Path   string `json:"path"`
	Type   string `json:"type"`
	Size   int64  `json:"size"`
	Number string `json:"maj:min"`
	Parent string `json:"pkname"`
}

// Find reads root's mount, then walks lsblk's parents from root's device up to its disk, through
// LVM and a crypt layer alike. It matches root's device by its number, as a VM's mount table may
// name /dev/root. It refuses a root that no block device holds, and one over two disks.
func Find(ctx context.Context, m effect.Machine) (Drive, error) {
	table, err := m.ReadFile("/proc/self/mountinfo")
	if err != nil {
		return Drive{}, err
	}
	var root *mounttable.Mount
	for _, mnt := range mounttable.Parse(string(table)) {
		if mnt.Point == "/" {
			root = &mnt
		}
	}
	if root == nil {
		return Drive{}, errors.New("the mount table holds no mount at /")
	}
	out, err := m.Run(ctx, "lsblk", "--json", "--bytes", "--list", "--output", "NAME,PATH,TYPE,SIZE,MAJ:MIN,PKNAME")
	if err != nil {
		return Drive{}, fmt.Errorf("lsblk: %w", err)
	}
	var list struct {
		Devices []block `json:"blockdevices"`
	}
	if err := json.Unmarshal(out, &list); err != nil {
		return Drive{}, fmt.Errorf("lsblk's list: %w", err)
	}
	var own []block
	for _, b := range list.Devices {
		if b.Number == root.Dev {
			own = append(own, b)
		}
	}
	if len(own) == 0 {
		return Drive{}, fmt.Errorf("root's device %s is no block device that lsblk lists", root.Source)
	}
	disks := map[string]block{}
	for _, b := range own {
		walk(list.Devices, b, disks, 0)
	}
	if len(disks) != 1 {
		return Drive{}, fmt.Errorf("root's device %s sits on %d disks: ws sizes root on one", root.Source, len(disks))
	}
	var disk block
	for _, d := range disks {
		disk = d
	}
	return Drive{Disk: disk.Path, Size: disk.Size, Device: own[0].Path, Dev: root.Dev, FS: root.Type, LVM: own[0].Type == "lvm"}, nil
}

// walk adds to disks each disk that b sits on, by each row of each parent.
func walk(all []block, b block, disks map[string]block, n int) {
	if b.Type == "disk" {
		disks[b.Path] = b
		return
	}
	if b.Parent == "" || n >= depth {
		return
	}
	for _, p := range all {
		if p.Name == b.Parent {
			walk(all, p, disks, n+1)
		}
	}
}
