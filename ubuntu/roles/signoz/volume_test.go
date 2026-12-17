package signoz_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/roles/signoz"
	"github.com/zadykian/ws/ubuntu/values"
)

const (
	gibBytes = 1 << 30
)

// disk is a root of 100 GiB with 50 GiB free, 4 KiB blocks.
func disk(freeGiB int) effecttest.Result {
	return effecttest.Result{Out: fmt.Appendf(nil, "4096 %d %d\n", 100*gibBytes/4096, freeGiB*gibBytes/4096)}
}

// host is a machine that can mount a loop device, with a root of 100 GiB and freeGiB of it free.
func host(freeGiB int) *effecttest.Machine {
	m := effecttest.NewMachine()
	m.Dirs["/var/lib/ws"] = 0o755
	m.Files["/dev/loop-control"] = nil
	m.Files["/proc/self/mountinfo"] = nil
	m.Results["stat -f -c %S %b %a /var/lib/ws"] = disk(freeGiB)
	return m
}

// withImage puts an image of sizeGiB on m, mounted on loop3 where mounted, whose filesystem holds
// fsGiB and whose device holds loopGiB.
func withImage(m *effecttest.Machine, sizeGiB, loopGiB, fsGiB int, mounted bool) {
	m.Files[signoz.VolumeImage] = nil
	m.Results["stat -c %s "+signoz.VolumeImage] = effecttest.Result{Out: fmt.Appendf(nil, "%d\n", sizeGiB*gibBytes)}
	if !mounted {
		return
	}
	m.Files["/proc/self/mountinfo"] = []byte("36 1 7:3 / " + signoz.VolumeMount + " rw,noatime - ext4 /dev/loop3 rw\n")
	m.Results["blockdev --getsize64 /dev/loop3"] = effecttest.Result{Out: fmt.Appendf(nil, "%d\n", loopGiB*gibBytes)}
	m.Results["dumpe2fs -h /dev/loop3"] = effecttest.Result{Out: fmt.Appendf(nil,
		"Filesystem volume name:   ws-clickhouse\nBlock count:              %d\nBlock size:               4096\n", fsGiB*gibBytes/4096)}
	m.Dirs[signoz.VolumeData] = 0o750
	m.Owners[signoz.VolumeData] = [2]int{101, 101}
}

func volumeOf(capGiB, percent int) values.Signoz {
	return values.Signoz{StorageCapGiB: capGiB, StorageCapDiskPercent: percent}
}

// plan returns the volume step's changes, as lines.
func plan(t *testing.T, m *effecttest.Machine, v values.Signoz) ([]string, error) {
	p, err := signoz.Volume(v, true, m)[0].Plan(t.Context())
	var lines []string
	for _, c := range p.Changes {
		lines = append(lines, c.String())
	}
	return lines, err
}

func TestAMissingImageIsMadeOfTheWantedSizeAndTakesItsBlocks(t *testing.T) {
	t.Parallel()
	m := host(50)
	for _, line := range []string{
		"mkdir -p -m 0700 " + signoz.VolumeDir, "mkdir -m 0755 " + signoz.VolumeImage + ".seed",
		"mkdir -m 0750 " + signoz.VolumeImage + ".seed/data",
		"chown 101:101 " + signoz.VolumeImage + ".seed/data",
		"install -m 0600 /dev/null " + signoz.VolumeImage + ".new",
		"fallocate -l 4294967296 " + signoz.VolumeImage + ".new",
		"mkfs.ext4 -q -m 0 -E nodiscard,lazy_itable_init=0 -L ws-clickhouse -d " + signoz.VolumeImage + ".seed " + signoz.VolumeImage + ".new",
	} {
		m.Results[line] = effecttest.Result{}
	}
	// 4 GiB is the smaller of 4 GiB and 50% of the root.
	p, err := signoz.Volume(volumeOf(4, 50), true, m)[0].Plan(t.Context())
	if err != nil || len(p.Changes) != 1 {
		t.Fatalf("changes = %v, err = %v", p.Changes, err)
	}
	if got := p.Changes[0].String(); !strings.Contains(got, "4.0 GiB") {
		t.Errorf("change = %q, want a volume of 4.0 GiB", got)
	}
	if err := signoz.Volume(volumeOf(4, 50), true, m)[0].Apply(t.Context(), p); err != nil {
		t.Fatal(err)
	}
	// mkfs zeroes the tables where a file has no zero range: the blocks are taken again after it.
	fresh := signoz.VolumeImage + ".new"
	want := "root mkfs.ext4 -q -m 0 -E nodiscard,lazy_itable_init=0 -L ws-clickhouse -d " + signoz.VolumeImage +
		".seed " + fresh + "|root fallocate -l 4294967296 " + fresh + "|root mv -T -- " + fresh + " " + signoz.VolumeImage
	if got := strings.Join(rootCalls(m), "|"); !strings.Contains(got, want) {
		t.Errorf("calls = %s, want them to hold %s", got, want)
	}
	if m.Calls[len(m.Calls)-1] != "root rm -rf -- "+signoz.VolumeImage+".seed" {
		t.Errorf("the seed stays: last call %q", m.Calls[len(m.Calls)-1])
	}
}

func TestTheWantedSizeIsTheSmallerOfTheGiBAndTheDiskShare(t *testing.T) {
	t.Parallel()
	m := host(50)
	if _, err := plan(t, m, volumeOf(512, 5)); err != nil {
		t.Fatal(err)
	}
	p, _ := signoz.Volume(volumeOf(512, 5), true, m)[0].Plan(t.Context())
	if got := p.Changes[0].String(); !strings.Contains(got, "5.0 GiB") {
		t.Errorf("change = %q, want 5%% of 100 GiB", got)
	}
}

// A share of 1025 MiB ends a MiB past a block group. mkfs leaves out a last group that small, so
// the filesystem would stay short of the file, and each run would plan a resize.
func TestTheWantedSizeIsWholeBlockGroups(t *testing.T) {
	t.Parallel()
	m := host(50)
	m.Results["stat -f -c %S %b %a /var/lib/ws"] = effecttest.Result{Out: fmt.Appendf(nil, "4096 %d %d\n", 4100*256, 3000*256)}
	withImage(m, 1, 1, 1, false)
	if lines, err := plan(t, m, volumeOf(512, 25)); err != nil || lines != nil {
		t.Errorf("changes = %v, err = %v; want none for an image of 1024 MiB where the share is 1025", lines, err)
	}
}

func TestARootThatWouldKeepUnderATenthFreeRefusesTheImage(t *testing.T) {
	t.Parallel()
	m := host(20)
	_, err := plan(t, m, volumeOf(15, 100))
	if err == nil || !strings.Contains(err.Error(), "the volume fits it at 10.0 GiB at most") {
		t.Errorf("err = %v, want the most that fits", err)
	}
	if _, err := plan(t, m, volumeOf(10, 100)); err != nil {
		t.Errorf("10 GiB leaves a tenth: %v", err)
	}
}

func TestAHostInAContainerRefusesTheVolume(t *testing.T) {
	t.Parallel()
	m := host(50)
	delete(m.Files, "/dev/loop-control")
	_, err := plan(t, m, volumeOf(4, 50))
	if err == nil || !strings.Contains(err.Error(), "a host in a container cannot mount ClickHouse's volume") {
		t.Errorf("err = %v", err)
	}
}

func TestAnImageOverTheWantedSizeIsRefusedWithTheRunbook(t *testing.T) {
	t.Parallel()
	m := host(50)
	withImage(m, 8, 8, 8, true)
	_, err := plan(t, m, volumeOf(4, 50))
	if err == nil || !strings.Contains(err.Error(), "ubuntu/runbook.md#signozs-volume") {
		t.Errorf("err = %v, want the runbook's name", err)
	}
}

func TestAnImageOfTheWantedSizePlansNothingMountedOrNot(t *testing.T) {
	t.Parallel()
	for _, mounted := range []bool{false, true} {
		m := host(50)
		withImage(m, 4, 4, 4, mounted)
		if got, err := plan(t, m, volumeOf(4, 50)); err != nil || len(got) != 0 {
			t.Errorf("mounted %v: changes %v, err %v", mounted, got, err)
		}
	}
}

func TestAMountedImageGrowsOnline(t *testing.T) {
	t.Parallel()
	m := host(50)
	withImage(m, 2, 2, 2, true)
	for _, line := range []string{"fallocate -l 3221225472 " + signoz.VolumeImage, "losetup -c /dev/loop3", "resize2fs /dev/loop3"} {
		m.Results[line] = effecttest.Result{}
	}
	s := signoz.Volume(volumeOf(3, 50), true, m)[0]
	p, err := s.Plan(t.Context())
	if err != nil || len(p.Changes) != 1 {
		t.Fatalf("changes = %v, err = %v", p.Changes, err)
	}
	if err := s.Apply(t.Context(), p); err != nil {
		t.Fatal(err)
	}
	want := "root fallocate -l 3221225472 " + signoz.VolumeImage + "|root losetup -c /dev/loop3|root resize2fs /dev/loop3|root fallocate -l 3221225472 " + signoz.VolumeImage
	if got := strings.Join(rootCalls(m), "|"); !strings.HasSuffix(got, want) {
		t.Errorf("calls = %s, want them to end with %s", got, want)
	}
}

func TestAnUnmountedImageGrowsAfterAFsck(t *testing.T) {
	t.Parallel()
	m := host(50)
	withImage(m, 2, 0, 0, false)
	for _, line := range []string{"fallocate -l 3221225472 " + signoz.VolumeImage,
		"e2fsck -f -p " + signoz.VolumeImage, "resize2fs " + signoz.VolumeImage} {
		m.Results[line] = effecttest.Result{}
	}
	s := signoz.Volume(volumeOf(3, 50), true, m)[0]
	p, err := s.Plan(t.Context())
	if err != nil || len(p.Changes) != 1 {
		t.Fatalf("changes = %v, err = %v", p.Changes, err)
	}
	if err := s.Apply(t.Context(), p); err != nil {
		t.Fatal(err)
	}
	want := "root fallocate -l 3221225472 " + signoz.VolumeImage + "|root e2fsck -f -p " + signoz.VolumeImage +
		"|root resize2fs " + signoz.VolumeImage + "|root fallocate -l 3221225472 " + signoz.VolumeImage
	if got := strings.Join(rootCalls(m), "|"); !strings.HasSuffix(got, want) {
		t.Errorf("calls = %s, want them to end with %s", got, want)
	}
}

func TestAGrowthThatLeavesTheRootUnderATenthFreeIsRefused(t *testing.T) {
	t.Parallel()
	m := host(12)
	withImage(m, 2, 2, 2, true)
	if _, err := plan(t, m, volumeOf(5, 100)); err == nil {
		t.Error("want a refusal: 3 GiB more leaves 9 GiB of 100")
	}
}

func TestADataDirectoryOfAnotherOwnerIsSetRight(t *testing.T) {
	t.Parallel()
	m := host(50)
	withImage(m, 4, 4, 4, true)
	m.Owners[signoz.VolumeData] = [2]int{0, 0}
	s := signoz.Volume(volumeOf(4, 50), true, m)[0]
	p, err := s.Plan(t.Context())
	if err != nil || len(p.Changes) != 1 {
		t.Fatalf("changes = %v, err = %v", p.Changes, err)
	}
	if err := s.Apply(t.Context(), p); err != nil {
		t.Fatal(err)
	}
	if m.Owners[signoz.VolumeData] != [2]int{101, 101} {
		t.Errorf("owner = %v", m.Owners[signoz.VolumeData])
	}
	if again, _ := plan(t, m, volumeOf(4, 50)); len(again) != 0 {
		t.Errorf("a second plan holds %v", again)
	}
}

func TestAFilesystemShortOfItsDeviceIsResized(t *testing.T) {
	t.Parallel()
	m := host(50)
	withImage(m, 4, 4, 3, true)
	if got, err := plan(t, m, volumeOf(4, 50)); err != nil || len(got) != 1 || !strings.Contains(got[0], "/dev/loop3") {
		t.Errorf("changes = %v, err = %v", got, err)
	}
}

func TestAFailedFallocateIsNamed(t *testing.T) {
	t.Parallel()
	m := host(50)
	withImage(m, 2, 2, 2, true)
	m.Results["fallocate -l 3221225472 "+signoz.VolumeImage] = effecttest.Result{Err: errors.New("no space")}
	s := signoz.Volume(volumeOf(3, 50), true, m)[0]
	p, _ := s.Plan(t.Context())
	if err := s.Apply(t.Context(), p); err == nil || !strings.Contains(err.Error(), "fallocate") {
		t.Errorf("err = %v", err)
	}
}

// rootCalls are the commands run as root, as the machine recorded them.
func rootCalls(m *effecttest.Machine) []string {
	var calls []string
	for _, c := range m.Calls {
		if strings.HasPrefix(c, "root ") {
			calls = append(calls, c)
		}
	}
	return calls
}
