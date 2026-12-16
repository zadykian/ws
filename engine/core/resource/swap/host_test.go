package swap

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strings"
	"time"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

var errBusy = errors.New("device or resource busy")

// host plays what the kernel and systemd do with zram0 and its units. The kernel resets no device
// that is swapped to or held open, and gives a size to a reset one alone.
type host struct {
	m *effecttest.Machine
	u *effecttest.Units
	// held is how many resets more a process that holds the device open makes the kernel refuse.
	held int
	// pulls is how many stops more another unit's start follows, which pulls the swap back in. With
	// canceled set it comes while the stop still runs, and systemd cancels the stop's job.
	pulls    int
	canceled bool
	// stuck keeps the swap on past its swapoff.
	stuck bool
	// limited is set once the setup unit used up its starts, which a reset of its failure clears.
	limited bool
	// stop is the line of the setup unit's stop, as systemd loaded it last.
	stop  string
	waits []time.Duration
}

// zram returns the swap of size MiB, nil for the RAM's, on h.
func (h *host) zram(size *int) Zram {
	return Zram{M: hostMachine{h.m, h}, U: hostUnits{h.u, h}, SizeMiB: size, Sleep: func(d time.Duration) { h.waits = append(h.waits, d) }}
}

func (h *host) size() string { return strings.TrimSpace(string(h.m.Files[sizePath])) }

func (h *host) swapped() bool {
	return strings.Contains(string(h.m.Files["/proc/swaps"]), zramDev)
}

// swapoff takes the swap off, which stops a setup unit that runs, as the unit is bound to the swap.
// That stop resets the device. A refused reset fails the unit, unless its line ignores one, and
// the unit of OnFailure= pulls the swap back in.
func (h *host) swapoff() {
	var kept []string
	for line := range strings.Lines(string(h.m.Files["/proc/swaps"])) {
		if !strings.HasPrefix(line, zramDev) {
			kept = append(kept, line)
		}
	}
	h.m.Files["/proc/swaps"] = []byte(strings.Join(kept, ""))
	h.state(swapUnit, effect.UnitState{})
	if !h.u.States[setupUnit].Active {
		return
	}
	h.state(setupUnit, effect.UnitState{})
	if err := h.reset(); err != nil && !strings.HasPrefix(h.stop, "-") {
		_ = h.swap()
	}
	if h.pulls > 0 {
		h.pulls--
		_ = h.swap()
	}
}

func (h *host) reset() error {
	if h.swapped() {
		return errBusy
	}
	if h.held > 0 {
		h.held--
		return errBusy
	}
	h.m.Files[sizePath] = []byte("0\n")
	return nil
}

func (h *host) state(name string, s effect.UnitState) {
	if h.u.States == nil {
		h.u.States = map[string]effect.UnitState{}
	}
	h.u.States[name] = s
}

// setup is a start of the setup unit. One that meets a size fails, and the unit of OnFailure= pulls
// it in again at once, until systemd's limit.
func (h *host) setup() error {
	if h.u.States[setupUnit].Active {
		return nil
	}
	if h.limited || h.size() != "" && h.size() != "0" {
		h.limited = true
		h.state(setupUnit, effect.UnitState{Failed: true})
		return errors.New("systemd job for " + setupUnit + " ended failed")
	}
	var mib int64
	_, text, _ := strings.Cut(string(h.m.Files[confPath]), "zram-size = ")
	if _, err := fmt.Sscan(text, &mib); err != nil {
		return err
	}
	h.m.Files[sizePath] = fmt.Appendf(nil, "%d\n", mib<<20)
	h.state(setupUnit, effect.UnitState{Active: true})
	return nil
}

// swap is a start of the swap, which the setup unit comes before.
func (h *host) swap() error {
	if err := h.setup(); err != nil || h.swapped() {
		return err
	}
	h.m.Files["/proc/swaps"] = append(h.m.Files["/proc/swaps"], zramSwap...)
	h.state(swapUnit, effect.UnitState{Active: true})
	return nil
}

type hostMachine struct {
	*effecttest.Machine
	h *host
}

func (m hostMachine) RunRoot(ctx context.Context, name string, args ...string) ([]byte, error) {
	line := strings.Join(append([]string{name}, args...), " ")
	if line != swapoffCall && line != resetCall {
		return m.Machine.RunRoot(ctx, name, args...)
	}
	m.Results[line] = effecttest.Result{}
	if _, err := m.Machine.RunRoot(ctx, name, args...); err != nil {
		return nil, err
	}
	if line == resetCall {
		return nil, m.h.reset()
	}
	if !m.h.stuck {
		m.h.swapoff()
	}
	return nil, nil
}

// WriteAtomic fails for the drop-in of a directory that is missing, as the machine's does.
func (m hostMachine) WriteAtomic(name string, data []byte, a effect.Attrs) error {
	if _, ok := m.Dirs[path.Dir(name)]; !ok && name == stopPath {
		return fs.ErrNotExist
	}
	return m.Machine.WriteAtomic(name, data, a)
}

type hostUnits struct {
	*effecttest.Units
	h *host
}

// Stop of the setup unit swaps the device off first, as the swap requires the unit.
func (u hostUnits) Stop(ctx context.Context, name string) error {
	if name != setupUnit {
		return u.Units.Stop(ctx, name)
	}
	u.Calls = append(u.Calls, "stop "+name)
	canceled := u.h.canceled && u.h.pulls > 0
	u.h.swapoff()
	if canceled {
		return errors.New("systemd job for " + name + " ended canceled")
	}
	return nil
}

func (u hostUnits) Start(_ context.Context, name string) error {
	u.Calls = append(u.Calls, "start "+name)
	if name == setupUnit {
		return u.h.setup()
	}
	return u.h.swap()
}

func (u hostUnits) ResetFailed(ctx context.Context, name string) error {
	u.h.limited = false
	return u.Units.ResetFailed(ctx, name)
}

func (u hostUnits) DaemonReload(ctx context.Context) error {
	for line := range strings.Lines(string(u.h.m.Files[stopPath])) {
		if stop, ok := strings.CutPrefix(line, "ExecStop="); ok {
			u.h.stop = strings.TrimSpace(stop)
		}
	}
	return u.Units.DaemonReload(ctx)
}
