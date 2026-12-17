// Package swap keeps the machine's one swap on zram, /dev/zram0, which systemd's zram-generator
// makes. zram keeps swapped pages compressed in memory: none reaches a disk, and none outlives a
// reboot. Every other area goes, the installer's /swap.img among them.
package swap

import (
	"context"
	"path"
	"time"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/engine/core/resource/file"
	"github.com/zadykian/ws/engine/core/resource/systemd"
)

const (
	// confPath stands over the package's /usr/lib/systemd/zram-generator.conf, which the generator
	// then leaves unread.
	confPath = "/etc/systemd/zram-generator.conf"
	// stopPath is the setup unit's drop-in, whose stop no refused reset fails (stopText).
	stopPath  = "/etc/systemd/system/" + setupUnit + ".d/ws-stop.conf"
	setupUnit = "systemd-zram-setup@zram0.service"
	swapUnit  = "dev-zram0.swap"
	zramDev   = "/dev/zram0"
	// sizePath holds the device's size in bytes, and 0 until the setup unit sets one.
	sizePath = "/sys/block/zram0/disksize"
	// generator is the package's tool. Its reset keeps the device, which zramctl's removes.
	generator = "/usr/lib/systemd/system-generators/zram-generator"
	// fstabSwap matches a line of /etc/fstab that swaps to an area, by its path, UUID or label.
	fstabSwap = `^[^#\s]\S*\s+\S+\s+swap(\s|$)`
	// installerLine is the line of the installer's /swap.img, which fstabSwap matches too.
	installerLine = "/swap.img none swap sw 0 0"
)

// installerFile is the installer's swap file. It goes, swapped to or not, as it holds old pages.
const installerFile = "/swap.img"

// Zram is /dev/zram0 of SizeMiB MiB as the machine's one swap, none at 0, and the RAM rounded up
// to a whole GiB where SizeMiB is nil. Each other area is swapped off once zram is on, and its line
// of /etc/fstab and its file go.
type Zram struct {
	M       effect.Machine
	U       effect.Units
	SizeMiB *int
	// Sleep waits between the resets of a device that is still open. Nil means time.Sleep.
	Sleep func(time.Duration)
}

// Plan reads the swap, refuses a swapoff that memory lacks room for, and plans the parts.
func (z Zram) Plan(ctx context.Context) ([]resource.Change, error) {
	st, err := read(z.M, z.SizeMiB)
	if err != nil {
		return nil, err
	}
	if err := st.guard(); err != nil {
		return nil, err
	}
	return resource.Joined(z.parts(st)).Plan(ctx)
}

// parts are the device, then the other areas' swapoff, their lines of /etc/fstab and their files.
// A device of another size than its config's is made again (device).
func (z Zram) parts(st swapState) []resource.Resource {
	conf := file.File{M: z.M, Path: confPath, Content: confText(st.WantMiB), Mode: 0o644}
	dir := file.Dir{M: z.M, Path: path.Dir(stopPath), Mode: 0o755, CreateOnly: true}
	stop := file.File{M: z.M, Path: stopPath, Content: []byte(stopText), Mode: 0o644}
	reload := func(of ...resource.Resource) systemd.DaemonReload { return systemd.DaemonReload{U: z.U, Watch: of} }
	parts := []resource.Resource{conf, dir, stop, reload(conf, stop), device{z: z, st: st}}
	if st.WantMiB == 0 {
		// The unit stops by the drop-in's stop, and before the reload that drops the device's units.
		parts = []resource.Resource{
			dir, stop, reload(stop), systemd.Unit{M: z.M, U: z.U, Name: setupUnit, Run: systemd.Stopped},
			conf, reload(conf),
		}
	}
	for _, a := range st.others() {
		parts = append(parts, swapoff{m: z.M, path: a.Path})
	}
	parts = append(parts, file.Line{M: z.M, Path: "/etc/fstab", Text: installerLine, Match: fstabSwap, Absent: true})
	for _, p := range st.files() {
		parts = append(parts, file.Absent{M: z.M, Path: p})
	}
	return parts
}

// swapoff stops the swap to an area other than zram.
type swapoff struct {
	m    effect.Machine
	path string
}

type swapoffChange struct{ s swapoff }

func (c swapoffChange) String() string { return "stop swapping to " + c.s.path }

func (c swapoffChange) Apply(ctx context.Context) error {
	_, err := c.s.m.RunRoot(ctx, "swapoff", "--", c.s.path)
	return err
}

// Plan plans the swapoff: the area is on /proc/swaps as the plan reads it.
func (s swapoff) Plan(context.Context) ([]resource.Change, error) {
	return []resource.Change{swapoffChange{s}}, nil
}
