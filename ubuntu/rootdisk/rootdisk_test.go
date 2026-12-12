package rootdisk_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/rootdisk"
)

const (
	lsblk = "lsblk --json --bytes --list --output NAME,PATH,TYPE,SIZE,MAJ:MIN,PKNAME"
	gib   = int64(1) << 30
	tb    = int64(1_000_000_000_000)
)

// row is a line of lsblk's list, as its JSON prints it, with no parent where parent is empty.
func row(name, typ string, size int64, number, parent string) string {
	pk := "null"
	if parent != "" {
		pk = `"` + parent + `"`
	}
	path := "/dev/" + name
	if typ == "lvm" || typ == "crypt" {
		path = "/dev/mapper/" + name
	}
	return fmt.Sprintf(`{"name":%q,"path":%q,"type":%q,"size":%d,"maj:min":%q,"pkname":%s}`, name, path, typ, size, number, pk)
}

// machine is a machine whose root is mounted from the device number dev, of type fs, and whose
// lsblk lists rows.
func machine(dev, fs string, rows ...string) *effecttest.Machine {
	m := effecttest.NewMachine()
	m.Files["/proc/self/mountinfo"] = []byte("22 1 0:21 / /proc rw - proc proc rw\n" +
		"29 1 " + dev + " / / rw,relatime shared:1 - " + fs + " /dev/root rw\n")
	m.Results[lsblk] = effecttest.Result{Out: []byte(`{"blockdevices":[` + strings.Join(rows, ",") + "]}")}
	return m
}

// installer is the installer's LVM layout on a 4 TB nvme1n1, beside another drive and a loop.
func installer() []string {
	return []string{
		row("loop0", "loop", 70033408, "7:0", ""),
		row("nvme0n1", "disk", tb, "259:0", ""),
		row("nvme0n1p1", "part", tb, "259:1", "nvme0n1"),
		row("nvme1n1", "disk", 4*tb, "259:2", ""),
		row("nvme1n1p1", "part", 1*gib, "259:3", "nvme1n1"),
		row("nvme1n1p2", "part", 2*gib, "259:4", "nvme1n1"),
		row("nvme1n1p3", "part", 4*tb-3*gib, "259:5", "nvme1n1"),
		row("ubuntu--vg-ubuntu--lv", "lvm", 100*gib, "252:0", "nvme1n1p3"),
	}
}

func TestRootOnTheInstallersLVMFindsItsDrive(t *testing.T) {
	d, err := rootdisk.Find(t.Context(), machine("252:0", "ext4", installer()...))
	want := rootdisk.Drive{Disk: "/dev/nvme1n1", Size: 4 * tb, Device: "/dev/mapper/ubuntu--vg-ubuntu--lv", Dev: "252:0", FS: "ext4", LVM: true}
	if err != nil || d != want {
		t.Errorf("Find = %+v, %v; want %+v", d, err, want)
	}
}

// A VM's mount table names /dev/root, which lsblk lists by no path: the number finds it.
func TestRootOnAPartitionFindsItsDrive(t *testing.T) {
	m := machine("8:1", "ext4", row("sda", "disk", 256*gib, "8:0", ""), row("sda1", "part", 255*gib, "8:1", "sda"))
	d, err := rootdisk.Find(t.Context(), m)
	if err != nil || d.Disk != "/dev/sda" || d.Size != 256*gib || d.Device != "/dev/sda1" || d.LVM {
		t.Errorf("Find = %+v, %v; want sda, not LVM", d, err)
	}
}

func TestRootThroughCryptFindsItsDrive(t *testing.T) {
	m := machine("252:1", "ext4",
		row("nvme0n1", "disk", 2*tb, "259:0", ""), row("nvme0n1p3", "part", 2*tb-3*gib, "259:3", "nvme0n1"),
		row("dm_crypt-0", "crypt", 2*tb-3*gib, "252:0", "nvme0n1p3"),
		row("ubuntu--vg-ubuntu--lv", "lvm", 100*gib, "252:1", "dm_crypt-0"))
	d, err := rootdisk.Find(t.Context(), m)
	if err != nil || d.Disk != "/dev/nvme0n1" || !d.LVM {
		t.Errorf("Find = %+v, %v; want nvme0n1 through the crypt layer", d, err)
	}
}

// btrfs and a container's overlay mount from an anonymous number that no block device holds.
func TestRootOnNoBlockDeviceIsRefused(t *testing.T) {
	_, err := rootdisk.Find(t.Context(), machine("0:31", "btrfs", installer()...))
	if err == nil || !strings.Contains(err.Error(), "no block device that lsblk lists") {
		t.Errorf("Find = %v, want root refused", err)
	}
}

// A mirror lists root's device once for each of its parents.
func TestRootOverTwoDisksIsRefused(t *testing.T) {
	m := machine("9:0", "ext4",
		row("sda", "disk", tb, "8:0", ""), row("sda1", "part", tb, "8:1", "sda"),
		row("sdb", "disk", tb, "8:16", ""), row("sdb1", "part", tb, "8:17", "sdb"),
		row("md0", "raid1", tb, "9:0", "sda1"), row("md0", "raid1", tb, "9:0", "sdb1"))
	_, err := rootdisk.Find(t.Context(), m)
	if err == nil || !strings.Contains(err.Error(), "sits on 2 disks") {
		t.Errorf("Find = %v, want root over two disks refused", err)
	}
}

func TestBudgetIsAnEighthUpTo256GiB(t *testing.T) {
	for size, want := range map[int64]int64{tb: 116 * gib, 4 * tb: 256 * gib, 2 * tb: 232 * gib, 800 * gib: 100 * gib} {
		if got := rootdisk.Budget(size); got != want {
			t.Errorf("Budget(%d) = %d GiB, want %d GiB", size, got/gib, want/gib)
		}
	}
}
