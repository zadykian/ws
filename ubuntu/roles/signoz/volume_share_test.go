package signoz_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/roles/signoz"
)

// onDrive puts m's root on an LVM volume of a drive of size bytes, as lsblk's tree holds it, beside
// what the mount table holds.
func onDrive(m *effecttest.Machine, size int64) {
	m.Files["/proc/self/mountinfo"] = append([]byte("29 1 252:0 / / rw - ext4 /dev/mapper/ubuntu--vg-ubuntu--lv rw\n"),
		m.Files["/proc/self/mountinfo"]...)
	m.Results["lsblk --json --bytes --output NAME,PATH,TYPE,SIZE,MAJ:MIN"] = effecttest.Result{Out: fmt.Appendf(nil,
		`{"blockdevices":[{"name":"nvme0n1","path":"/dev/nvme0n1","type":"disk","size":%d,"maj:min":"259:0","children":[`+
			`{"name":"nvme0n1p3","path":"/dev/nvme0n1p3","type":"part","size":%d,"maj:min":"259:3","children":[`+
			`{"name":"ubuntu--vg-ubuntu--lv","path":"/dev/mapper/ubuntu--vg-ubuntu--lv","type":"lvm","size":%d,"maj:min":"252:0"}]}]}]}`,
		size, size, 100*gibBytes)}
}

// With no percent, the share is B of the drive that holds root: an eighth of it, up to 256 GiB.
func TestTheCapIsAnEighthOfTheDriveWhereThePercentIsUnset(t *testing.T) {
	t.Parallel()
	for drive, want := range map[int64]int{4_000_000_000_000: 256, 400 * gibBytes: 50} {
		m := host(50)
		withImage(m, want, 0, 0, false)
		onDrive(m, drive)
		if got, err := plan(t, m, volumeOf(256, 0)); err != nil || len(got) != 0 {
			t.Errorf("a drive of %d GiB: changes %v, err %v; want none for an image of %d GiB", drive/gibBytes, got, err, want)
		}
	}
}

// The GiB value stays a cap over the drive's share, as CI's runner sets 2.
func TestTheGiBCapsTheDrivesShare(t *testing.T) {
	t.Parallel()
	m := host(50)
	withImage(m, 8, 8, 8, true)
	onDrive(m, 4_000_000_000_000)
	if _, err := plan(t, m, volumeOf(2, 0)); err == nil || !strings.Contains(err.Error(), "over its cap of 2.0 GiB") {
		t.Errorf("err = %v, want the image over a cap of 2 GiB", err)
	}
}

// A btrfs root mounts from a number that lsblk lists for no device: the error names the percent,
// which reads the root's filesystem alone.
func TestARootThatLsblkDoesNotListNamesThePercent(t *testing.T) {
	t.Parallel()
	m := host(50)
	withImage(m, 10, 0, 0, false)
	onDrive(m, 400*gibBytes)
	m.Files["/proc/self/mountinfo"] = []byte("29 1 0:35 / / rw - btrfs /dev/nvme0n1p3 rw\n")
	if _, err := plan(t, m, volumeOf(256, 0)); err == nil || !strings.Contains(err.Error(), "WS_SIGNOZ_STORAGE_CAP_DISK_PERCENT") {
		t.Errorf("err = %v, want the percent named", err)
	}
}

// A percent that is set reads the root's filesystem, not the drive, which no lsblk then reads.
func TestTheCapIsThePercentOfTheRootWhereSet(t *testing.T) {
	t.Parallel()
	m := host(50)
	withImage(m, 10, 0, 0, false)
	if got, err := plan(t, m, volumeOf(256, 10)); err != nil || len(got) != 0 {
		t.Errorf("changes %v, err %v; want none for 10%% of a root of 100 GiB", got, err)
	}
}

// Where WS_INCUS_POOL_SOURCE is set, the incus role grows no root, so an unset percent takes a
// quarter of the root it has, and no lsblk reads the drive.
func TestTheCapIsAQuarterOfARootThatNeverGrew(t *testing.T) {
	t.Parallel()
	m := host(90)
	withImage(m, 25, 0, 0, false)
	onDrive(m, 4_000_000_000_000)
	p, err := signoz.Volume(volumeOf(256, 0), false, m)[0].Plan(t.Context())
	if err != nil || len(p.Changes) != 0 {
		t.Errorf("changes %v, err %v; want none for 25 GiB of a root of 100 GiB", p.Changes, err)
	}
	if slices.ContainsFunc(m.Calls, func(c string) bool { return strings.Contains(c, "lsblk") }) {
		t.Errorf("calls = %q, want no lsblk", m.Calls)
	}
}
