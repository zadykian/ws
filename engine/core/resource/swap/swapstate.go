package swap

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strconv"
	"strings"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource/file"
)

// swapState is everything that the swap's plan reads, so that the plan is a function of it.
type swapState struct {
	WantMiB  int64  // the device's size, and 0 for none
	Areas    []area // from /proc/swaps
	AvailKiB int64  // MemAvailable, from /proc/meminfo
	Conf     []byte // the generator's config as it stands, and nil where there is none
	// DiskBytes is the size that the kernel holds for /dev/zram0, and 0 for a device that is not
	// set up, or for none.
	DiskBytes int64
}

// read reads the swap's state from the machine.
func read(m effect.Machine, size *int) (swapState, error) {
	swaps, err := m.ReadFile("/proc/swaps")
	if err != nil {
		return swapState{}, err
	}
	areas, err := swapAreas(string(swaps))
	if err != nil {
		return swapState{}, err
	}
	info, err := m.ReadFile("/proc/meminfo")
	if err != nil {
		return swapState{}, err
	}
	avail, err := meminfo(string(info), "MemAvailable")
	if err != nil {
		return swapState{}, err
	}
	want, err := wantMiB(size, string(info))
	if err != nil {
		return swapState{}, err
	}
	conf, err := m.ReadRootFile(confPath)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return swapState{}, err
	}
	disk, err := diskBytes(m)
	if err != nil {
		return swapState{}, err
	}
	return swapState{WantMiB: want, Areas: areas, AvailKiB: avail, Conf: conf, DiskBytes: disk}, nil
}

// diskBytes reads the device's size from sysfs, whose file is missing where there is no device.
func diskBytes(m effect.Machine) (int64, error) {
	text, err := m.ReadFile(sizePath)
	if errors.Is(err, fs.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	n, err := strconv.ParseInt(strings.TrimSpace(string(text)), 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", sizePath, err)
	}
	return n, nil
}

// wantMiB returns the device's size: the setting, or the RAM rounded up to a whole GiB where none
// is set.
func wantMiB(size *int, meminfoText string) (int64, error) {
	if size == nil {
		total, err := meminfo(meminfoText, "MemTotal")
		return ramSwapMiB(total), err
	}
	if *size < 0 {
		return 0, fmt.Errorf("the swap's size is %d MiB: it takes a whole number of MiB, or 0 for none", *size)
	}
	return int64(*size), nil
}

// confText is the generator's config for a device of mib MiB, or for none at 0. The generator
// takes zram-size in MiB.
func confText(mib int64) []byte {
	head := file.Header("#") + "\n"
	if mib == 0 {
		return []byte(head + "#\n# No device: the swap's size is 0. This file stands over the package's, which makes one.\n")
	}
	return fmt.Appendf(nil, "%s[zram0]\nzram-size = %d\n", head, mib)
}

// others are the areas that go: each but a zram device's.
func (s swapState) others() []area {
	return slices.DeleteFunc(slices.Clone(s.Areas), area.zram)
}

// files are the swap files that go: each other area's that is a file, and the installer's.
func (s swapState) files() []string {
	paths := []string{installerFile}
	for _, a := range s.others() {
		if a.File && !slices.Contains(paths, a.Path) {
			paths = append(paths, a.Path)
		}
	}
	return paths
}

// stale reports whether the device is to be made again: it has a size, and another than the wanted
// one, or no swap on it. The kernel sets a size on a reset device alone, so the setup unit's
// start fails on a stale one.
func (s swapState) stale() bool {
	on := slices.ContainsFunc(s.Areas, func(a area) bool { return a.Path == zramDev })
	return s.DiskBytes != 0 && (s.DiskBytes != s.WantMiB<<20 || !on)
}

// guard refuses the swapoffs of one run that bring back more than half the memory available in
// all, as the OOM killer ends processes where it does not fit. /dev/zram0 goes off too where its size changes or it goes.
func (s swapState) guard() error {
	again := s.WantMiB == 0 || !bytes.Equal(s.Conf, confText(s.WantMiB))
	var back int64
	for _, a := range s.Areas {
		if a.zram() && (a.Path != zramDev || !again) {
			continue
		}
		if back += a.UsedKiB; back*2 > s.AvailKiB {
			return fmt.Errorf("swapping off %s brings back %d MiB in all, and memory has %d MiB available. "+
				"It needs twice what comes back: free memory, then run again", a.Path, back/1024, s.AvailKiB/1024)
		}
	}
	return nil
}

// zram reports whether the area is a zram device, which the kernel lists as /dev/zramN.
func (a area) zram() bool { return strings.HasPrefix(a.Path, "/dev/zram") }
