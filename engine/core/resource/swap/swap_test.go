package swap

import (
	"fmt"
	"path"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/resource"
)

const (
	meminfoText = "MemTotal:       16314752 kB\nMemAvailable:    8000000 kB\n"
	swapsHeader = "Filename Type Size Used Priority\n"
	rootFS      = "/dev/sda1 / ext4 defaults 0 1\n"
	zramSwap    = "/dev/zram0\tpartition\t16777212\t0\t100\n"
	resetCall   = generator + " --reset-device zram0"
	swapoffCall = "swapoff -- " + zramDev
)

// zramMachine is a machine whose /proc/swaps lists swaps, with the RAM of meminfoText.
func zramMachine(swaps string) *effecttest.Machine {
	m := effecttest.NewMachine()
	m.Files["/proc/swaps"] = []byte(swapsHeader + swaps)
	m.Files["/proc/meminfo"] = []byte(meminfoText)
	m.Files["/etc/fstab"] = []byte(rootFS)
	m.Root["/etc/fstab"] = effect.Attrs{Mode: 0o644}
	return m
}

// newHost is a host whose /proc/swaps lists swaps, and where no unit runs.
func newHost(swaps string) *host {
	return &host{m: zramMachine(swaps), u: &effecttest.Units{}}
}

// settled is a host with the device of size MiB, set up and swapped to.
func settled(size int64) *host {
	h := newHost(zramSwap)
	for path, text := range map[string][]byte{confPath: confText(size), stopPath: []byte(stopText)} {
		h.m.Files[path], h.m.Root[path] = text, effect.Attrs{Mode: 0o644}
	}
	h.m.Dirs[path.Dir(stopPath)] = 0o755
	h.m.Files[sizePath] = fmt.Appendf(nil, "%d\n", size<<20)
	h.u.States = map[string]effect.UnitState{setupUnit: {Active: true}, swapUnit: {Active: true}}
	h.stop = "-" + resetCall
	return h
}

// packaged is a settled host whose setup unit has the package's stop, as on a first setup.
func packaged(size int64) *host {
	h := settled(size)
	delete(h.m.Files, stopPath)
	delete(h.m.Root, stopPath)
	delete(h.m.Dirs, path.Dir(stopPath))
	h.stop = resetCall
	return h
}

// apply plans the swap of size MiB, nil for the RAM's, applies it, and returns its headlines and
// the error.
func apply(t *testing.T, h *host, size *int) ([]string, error) {
	t.Helper()
	g := resource.Group{Title: "Swap", Parts: []resource.Resource{h.zram(size)}}
	p, err := g.Plan(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, c := range p.Changes {
		got = append(got, c.String())
	}
	return got, g.Apply(t.Context(), p)
}

func TestZramOnANewMachine(t *testing.T) {
	t.Parallel()
	m := zramMachine("/swap.img file 4194300 1024 -2\n/dev/sda2 partition 1000 0 -3\n")
	m.Files["/etc/fstab"] = []byte(rootFS + "/swap.img none swap sw 0 0\n#/old none swap sw 0 0\nUUID=ab-cd none swap sw\n")
	m.Files["/swap.img"], m.Root["/swap.img"] = nil, effect.Attrs{Mode: 0o600}
	for _, c := range []string{"swapoff -- /swap.img", "swapoff -- /dev/sda2"} {
		m.Results[c] = effecttest.Result{}
	}
	h := &host{m: m, u: &effecttest.Units{}}
	if _, err := apply(t, h, nil); err != nil {
		t.Fatal(err)
	}
	// The RAM, 15932 MiB, rounded up to a whole GiB.
	if got := string(m.Files[confPath]); !strings.HasSuffix(got, "[zram0]\nzram-size = 16384\n") {
		t.Errorf("the generator's config:\n%s", got)
	}
	if want := []string{"daemon-reload", "start " + setupUnit, "start " + swapUnit}; !slices.Equal(h.u.Calls, want) {
		t.Errorf("units' calls = %q, want %q", h.u.Calls, want)
	}
	var root []string
	for _, c := range m.Calls {
		if strings.HasPrefix(c, "root swapoff") || strings.HasPrefix(c, "root rm -rf") {
			root = append(root, c)
		}
	}
	if want := []string{"root swapoff -- /swap.img", "root swapoff -- /dev/sda2", "root rm -rf -- /swap.img"}; !slices.Equal(root, want) {
		t.Errorf("root's calls = %q, want %q: zram on first, then the others off, and no device removed", root, want)
	}
	if got := string(m.Files["/etc/fstab"]); got != rootFS+"#/old none swap sw 0 0\n" {
		t.Errorf("fstab = %q, want no swap line but the comment", got)
	}
}

func TestZramSettled(t *testing.T) {
	t.Parallel()
	if got, err := apply(t, settled(16384), nil); got != nil || err != nil {
		t.Errorf("plan = %q, %v, want none", got, err)
	}
}

// The generator's swap of a new host may have the wanted size, so the drop-in alone is written.
func TestZramOfTheWantedSizeLoadsItsDropIn(t *testing.T) {
	t.Parallel()
	h := packaged(64)
	if _, err := apply(t, h, new(64)); err != nil {
		t.Fatal(err)
	}
	if want := []string{"daemon-reload"}; !slices.Equal(h.u.Calls, want) || h.stop != "-"+resetCall {
		t.Errorf("units' calls = %q and the loaded stop = %q, want %q and the drop-in's", h.u.Calls, h.stop, want)
	}
}

func TestZramRefusesASwapoffThatMemoryLacks(t *testing.T) {
	t.Parallel()
	m, u := zramMachine("/swap.img file 4194300 8000000 -2\n"), &effecttest.Units{}
	z := Zram{M: m, U: u, SizeMiB: new(64)}
	if _, err := z.Plan(t.Context()); err == nil || !strings.Contains(err.Error(), "swapping off /swap.img brings back 7812 MiB") {
		t.Errorf("plan = %v, want the swapoff refused", err)
	}
	if len(u.Calls) != 0 || slices.ContainsFunc(m.Calls, func(c string) bool { return strings.HasPrefix(c, "root ") }) {
		t.Errorf("calls %q, %q: want nothing changed", u.Calls, m.Calls)
	}
}

func TestZramReadsTheDevicesSize(t *testing.T) {
	t.Parallel()
	m := zramMachine("")
	if st, err := read(m, new(64)); err != nil || st.DiskBytes != 0 {
		t.Errorf("with no device: %d bytes, %v, want 0", st.DiskBytes, err)
	}
	m.Files[sizePath] = []byte("67108864\n")
	if st, err := read(m, new(64)); err != nil || st.DiskBytes != 64<<20 {
		t.Errorf("a device of 64 MiB: %d bytes, %v", st.DiskBytes, err)
	}
	m.Files[sizePath] = []byte("none\n")
	if _, err := read(m, new(64)); err == nil || !strings.Contains(err.Error(), sizePath) {
		t.Errorf("a size that is no number: %v, want the file named", err)
	}
}

func TestZramRefusesANegativeSize(t *testing.T) {
	t.Parallel()
	m := zramMachine("")
	if _, err := (Zram{M: m, U: &effecttest.Units{}, SizeMiB: new(-1)}).Plan(t.Context()); err == nil || !strings.Contains(err.Error(), "-1 MiB") {
		t.Errorf("plan = %v, want the size refused", err)
	}
}
