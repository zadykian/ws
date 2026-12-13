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

// block is a device of lsblk's tree, with the devices it holds. The tree lists a device under each
// of its parents, as its list prints it once: a mirror or an LVM volume over two disks sits under
// both.
type block struct {
	Path     string  `json:"path"`
	Type     string  `json:"type"`
	Size     int64   `json:"size"`
	Number   string  `json:"maj:min"`
	Children []block `json:"children"`
}

// Find reads root's mount, then finds root's device in lsblk's tree under each disk, through LVM
// and a crypt layer alike. It matches root's device by its number, as a VM's mount table may name
// /dev/root. It refuses a root that no block device holds, and one over two disks.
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
	// NAME carries the tree: lsblk prints a list where the columns lack it.
	out, err := m.Run(ctx, "lsblk", "--json", "--bytes", "--output", "NAME,PATH,TYPE,SIZE,MAJ:MIN")
	if err != nil {
		return Drive{}, fmt.Errorf("lsblk: %w", err)
	}
	var tree struct {
		Devices []block `json:"blockdevices"`
	}
	if err := json.Unmarshal(out, &tree); err != nil {
		return Drive{}, fmt.Errorf("lsblk's tree: %w", err)
	}
	var own *block
	var disks []block
	for _, top := range tree.Devices {
		b := top.find(root.Dev)
		if b == nil {
			continue
		}
		own = b
		if top.Type == "disk" {
			disks = append(disks, top)
		}
	}
	if own == nil {
		return Drive{}, fmt.Errorf("root's device %s is no block device that lsblk lists", root.Source)
	}
	if len(disks) != 1 {
		return Drive{}, fmt.Errorf("root's device %s sits on %d disks: ws sizes root on one", root.Source, len(disks))
	}
	return Drive{Disk: disks[0].Path, Size: disks[0].Size, Device: own.Path, Dev: root.Dev, FS: root.Type, LVM: own.Type == "lvm"}, nil
}

// find returns the device of the number in b's tree, b itself included, or nil.
func (b *block) find(number string) *block {
	if b.Number == number {
		return b
	}
	for i := range b.Children {
		if found := b.Children[i].find(number); found != nil {
			return found
		}
	}
	return nil
}
