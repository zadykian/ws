package incus

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

const (
	tb       = int64(1_000_000_000_000)
	lvsLine  = "lvs --reportformat json --units b --nosuffix -o vg_name,lv_name,lv_size,lv_kernel_major,lv_kernel_minor"
	vgsLine  = "vgs --reportformat json --units b --nosuffix -o pv_count,vg_free ubuntu-vg"
	rootDev  = "/dev/mapper/ubuntu--vg-ubuntu--lv"
	lsblkRun = "lsblk --json --bytes --output NAME,PATH,TYPE,SIZE,MAJ:MIN"
)

// rootOn is a machine whose root, of type fs, is the installer's volume of rootGiB on a drive of
// 1 TB, whose B is 116 GiB. The group holds freeGiB more, and an ext4 that fills the volume. Incus
// holds no pool.
func rootOn(fs string, rootGiB, freeGiB int64) *effecttest.Machine {
	m := effecttest.NewMachine()
	m.Files["/proc/self/mountinfo"] = []byte("29 1 252:0 / / rw,relatime shared:1 - " + fs + " " + rootDev + " rw\n")
	m.Results[lsblkRun] = effecttest.Result{Out: fmt.Appendf(nil, `{"blockdevices":[`+
		`{"name":"nvme1n1","path":"/dev/nvme1n1","type":"disk","size":%d,"maj:min":"259:2","children":[`+
		`{"name":"nvme1n1p3","path":"/dev/nvme1n1p3","type":"part","size":%d,"maj:min":"259:5","children":[`+
		`{"name":"ubuntu--vg-ubuntu--lv","path":"%s","type":"lvm","size":%d,"maj:min":"252:0"}]}]}]}`,
		tb, tb, rootDev, rootGiB*gib)}
	withVolumes(m, fmt.Sprintf(`{"vg_name":"ubuntu-vg","lv_name":"ubuntu-lv","lv_size":"%d","lv_kernel_major":"252","lv_kernel_minor":"0"}`, rootGiB*gib))
	m.Results[vgsLine] = effecttest.Result{Out: fmt.Appendf(nil, `{"report":[{"vg":[{"pv_count":"1","vg_free":"%d"}]}]}`, freeGiB*gib)}
	withExt4(m, rootGiB*gib)
	withPool(m, "")
	return m
}

// withPool makes Incus hold the pool ws on the device source, or no pool where source is empty.
func withPool(m *effecttest.Machine, source string) {
	list := "[]"
	if source != "" {
		list = `[{"name":"ws","driver":"zfs","config":{"source":"ws","volatile.initial_source":"` + source + `"}}]`
	}
	m.Results["incus storage list --format json"] = effecttest.Result{Out: []byte(list)}
}

// withVolumes makes lvs list the rows.
func withVolumes(m *effecttest.Machine, rows ...string) {
	m.Results[lvsLine] = effecttest.Result{Out: []byte(`{"report":[{"lv":[` + strings.Join(rows, ",") + `]}]}`)}
}

// withExt4 makes root's ext4 hold size bytes, in blocks of 4 KiB.
func withExt4(m *effecttest.Machine, size int64) {
	m.Results["dumpe2fs -h "+rootDev] = effecttest.Result{Out: fmt.Appendf(nil,
		"Filesystem volume name:   <none>\nBlock count:              %d\nBlock size:               4096\nBlocks per group:         32768\n", size/4096)}
}

// lvmPlan returns the step's changes, as lines, or its error as one.
func lvmPlan(t *testing.T, m *effecttest.Machine) []string {
	t.Helper()
	changes, err := LVM(m).Plan(t.Context())
	if err != nil {
		return []string{"error: " + err.Error()}
	}
	var lines []string
	for _, c := range changes {
		lines = append(lines, c.String())
	}
	return lines
}

// A 1 TB drive's B is 116 GiB: root grows from the installer's 100 GiB to 232, and ws-pool takes the
// rest of the group.
func TestRootOnTheInstallersLayoutGrowsAndMakesThePool(t *testing.T) {
	t.Parallel()
	m := rootOn("ext4", 100, 828)
	m.Results["lvextend -r -L 249108103168b ubuntu-vg/ubuntu-lv"] = effecttest.Result{}
	m.Results["lvcreate -y -n ws-pool -l 100%FREE ubuntu-vg"] = effecttest.Result{}
	changes, err := LVM(m).Plan(t.Context())
	if err != nil || len(changes) != 2 {
		t.Fatalf("changes = %v, err = %v", changes, err)
	}
	want := []string{"grow root's volume ubuntu-vg/ubuntu-lv and its ext4 from 100.0 GiB to 232.0 GiB",
		"make the LVM volume ws-pool of 696.0 GiB, the free rest of ubuntu-vg"}
	for i, c := range changes {
		if c.String() != want[i] {
			t.Errorf("change %d = %q, want %q", i, c, want[i])
		}
		if err := c.Apply(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	if i, j := slices.Index(m.Calls, "root lvextend -r -L 249108103168b ubuntu-vg/ubuntu-lv"),
		slices.Index(m.Calls, "root lvcreate -y -n ws-pool -l 100%FREE ubuntu-vg"); i < 0 || j < i {
		t.Errorf("calls = %q, want lvextend, then lvcreate", m.Calls)
	}
}

func TestAPoolAlreadyMadeChangesNothing(t *testing.T) {
	t.Parallel()
	m := rootOn("ext4", 232, 0)
	withVolumes(m, `{"vg_name":"ubuntu-vg","lv_name":"ubuntu-lv","lv_size":"249108103168","lv_kernel_major":"252","lv_kernel_minor":"0"}`,
		`{"vg_name":"ubuntu-vg","lv_name":"ws-pool","lv_size":"747324309504","lv_kernel_major":"252","lv_kernel_minor":"1"}`)
	if got := lvmPlan(t, m); len(got) != 0 {
		t.Errorf("changes = %q, want none", got)
	}
	if slices.ContainsFunc(m.Calls, func(c string) bool { return strings.HasPrefix(c, "root vgs") }) {
		t.Errorf("calls = %q, want no read of the group once ws-pool exists", m.Calls)
	}
}

// A pool that Incus holds on another device, as where WS_INCUS_POOL_SOURCE was taken out, is
// refused before root grows or ws-pool takes the group's free extents.
func TestAPoolOnAnotherDeviceIsRefusedBeforeAnyChange(t *testing.T) {
	t.Parallel()
	m := rootOn("ext4", 100, 828)
	withPool(m, "/dev/disk/by-id/nvme-other-part1")
	got := lvmPlan(t, m)
	if len(got) != 1 || !strings.Contains(got[0], `the storage pool ws: the pool sits on "/dev/disk/by-id/nvme-other-part1", `+
		`not "/dev/ubuntu-vg/ws-pool"`) || !strings.Contains(got[0], "set WS_INCUS_POOL_SOURCE to it") {
		t.Errorf("result = %q, want the pool's device refused", got)
	}
	if slices.ContainsFunc(m.Calls, func(c string) bool { return strings.HasPrefix(c, "root vgs") }) {
		t.Errorf("calls = %q, want no read of the group", m.Calls)
	}
}

// The pool on ws-pool is the step's own, which a second run leaves.
func TestAPoolOnWsPoolChangesNothing(t *testing.T) {
	t.Parallel()
	m := rootOn("ext4", 232, 0)
	withVolumes(m, `{"vg_name":"ubuntu-vg","lv_name":"ubuntu-lv","lv_size":"249108103168","lv_kernel_major":"252","lv_kernel_minor":"0"}`,
		`{"vg_name":"ubuntu-vg","lv_name":"ws-pool","lv_size":"747324309504","lv_kernel_major":"252","lv_kernel_minor":"1"}`)
	withPool(m, "/dev/ubuntu-vg/ws-pool")
	if got := lvmPlan(t, m); len(got) != 0 {
		t.Errorf("changes = %q, want none", got)
	}
}

// A ws-pool of another group, as of another drive's installer, is no pool beside root.
func TestAPoolVolumeOfAnotherGroupIsNotRoots(t *testing.T) {
	t.Parallel()
	m := rootOn("ext4", 300, 600)
	withVolumes(m, `{"vg_name":"ubuntu-vg","lv_name":"ubuntu-lv","lv_size":"322122547200","lv_kernel_major":"252","lv_kernel_minor":"0"}`,
		`{"vg_name":"ubuntu-vg-1","lv_name":"ws-pool","lv_size":"1","lv_kernel_major":"252","lv_kernel_minor":"3"}`)
	if got := lvmPlan(t, m); len(got) != 1 || !strings.HasPrefix(got[0], "make the LVM volume ws-pool") {
		t.Errorf("changes = %q, want ws-pool made in ubuntu-vg", got)
	}
}

// ZFS never gives back its device, so root keeps what it holds over 2B.
func TestARootOverTwiceTheBudgetStays(t *testing.T) {
	t.Parallel()
	m := rootOn("ext4", 300, 600)
	got := lvmPlan(t, m)
	if len(got) != 1 || got[0] != "make the LVM volume ws-pool of 600.0 GiB, the free rest of ubuntu-vg" {
		t.Errorf("changes = %q, want ws-pool alone", got)
	}
}

// A run cut between lvextend's volume and its resize2fs leaves the ext4 short of the volume.
func TestAnExt4UnderItsVolumeIsGrown(t *testing.T) {
	t.Parallel()
	m := rootOn("ext4", 232, 696)
	withExt4(m, 100*gib)
	m.Results["resize2fs "+rootDev] = effecttest.Result{}
	got := lvmPlan(t, m)
	if len(got) != 2 || got[0] != "grow root's ext4 on "+rootDev+" to its volume's 232.0 GiB" {
		t.Fatalf("changes = %q, want the ext4 grown, then ws-pool", got)
	}
	// Less than a block group short is ext4's own rounding, which no run mends.
	withExt4(m, 232*gib-64<<20)
	if got := lvmPlan(t, m); len(got) != 1 {
		t.Errorf("changes = %q, want ws-pool alone", got)
	}
}

func TestRootOnNoLVMIsRefused(t *testing.T) {
	t.Parallel()
	m := rootOn("ext4", 100, 828)
	m.Results[lsblkRun] = effecttest.Result{Out: []byte(`{"blockdevices":[` +
		`{"name":"sda","path":"/dev/sda","type":"disk","size":1000000000000,"maj:min":"8:0","children":[` +
		`{"name":"sda2","path":"/dev/sda2","type":"part","size":990000000000,"maj:min":"252:0"}]}]}`)}
	got := lvmPlan(t, m)
	if len(got) != 1 || !strings.Contains(got[0], "root is /dev/sda2, on no LVM volume: reinstall") ||
		!strings.Contains(got[0], "WS_INCUS_POOL_SOURCE") {
		t.Errorf("result = %q, want the reinstall and the key named", got)
	}
}

// btrfs mounts root from an anonymous number that lsblk lists for no device.
func TestRootThatLsblkDoesNotListNamesTheKey(t *testing.T) {
	t.Parallel()
	m := rootOn("btrfs", 100, 828)
	m.Files["/proc/self/mountinfo"] = []byte("29 1 0:35 / / rw - btrfs /dev/nvme1n1p3 rw\n")
	got := lvmPlan(t, m)
	if len(got) != 1 || !strings.Contains(got[0], "no block device that lsblk lists") ||
		!strings.Contains(got[0], "WS_INCUS_POOL_SOURCE") {
		t.Errorf("result = %q, want root refused and the key named", got)
	}
}

func TestAGroupOfTwoVolumesIsRefused(t *testing.T) {
	t.Parallel()
	m := rootOn("ext4", 100, 828)
	m.Results[vgsLine] = effecttest.Result{Out: []byte(`{"report":[{"vg":[{"pv_count":"2","vg_free":"900000000000"}]}]}`)}
	if got := lvmPlan(t, m); len(got) != 1 || !strings.Contains(got[0], "root's group ubuntu-vg spans 2 physical volumes") {
		t.Errorf("result = %q, want the group refused", got)
	}
}

// The growth to 2B comes first: the group is refused where too little is left past the growth.
func TestAFullGroupIsRefused(t *testing.T) {
	t.Parallel()
	for _, m := range []*effecttest.Machine{rootOn("ext4", 300, 0), rootOn("ext4", 100, 132)} {
		got := lvmPlan(t, m)
		if len(got) != 1 || !strings.Contains(got[0], "under 1 GiB: free space in it, or set WS_INCUS_POOL_SOURCE") {
			t.Errorf("result = %q, want the full group refused", got)
		}
	}
}

func TestANonExt4RootIsRefused(t *testing.T) {
	t.Parallel()
	m := rootOn("xfs", 100, 828)
	if got := lvmPlan(t, m); len(got) != 1 || !strings.Contains(got[0], "root is xfs, not ext4: grow it to 232.0 GiB by hand") {
		t.Errorf("result = %q, want root's xfs refused", got)
	}
	// A root of 2B or more needs no growth, whatever its type.
	m = rootOn("xfs", 232, 600)
	if got := lvmPlan(t, m); len(got) != 1 || !strings.HasPrefix(got[0], "make the LVM volume ws-pool") {
		t.Errorf("result = %q, want ws-pool alone", got)
	}
}
