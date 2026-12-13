package swap

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/engine/core/resource/systemd"
)

// resetTries and resetPause bound the wait for the kernel to take a reset.
const (
	resetTries = 50
	resetPause = 100 * time.Millisecond
)

// device is zram0 set up at its config's size and swapped to. A stale one is made again, and any
// other has its units started where they do not run.
type device struct {
	z  Zram
	st swapState
}

func (d device) Plan(ctx context.Context) ([]resource.Change, error) {
	if d.st.stale() {
		return []resource.Change{remake{d.z}}, nil
	}
	return resource.Joined{
		systemd.Unit{M: d.z.M, U: d.z.U, Name: setupUnit, Run: systemd.Running},
		systemd.Unit{M: d.z.M, U: d.z.U, Name: swapUnit, Run: systemd.Running},
	}.Plan(ctx)
}

// remake makes the device again, and never by a restart of its setup unit. That unit's stop
// resets the device right after the swap goes off, which the kernel refuses while a process
// still holds the device open. The unit then fails and the device keeps its size, so that no
// start passes until a reset. A restart's job ends before the swap is back on, too.
//
// A machine may boot with a swap on the device that no unit owns, as GitHub's AWS runners do
// (#2390). No stop swaps it off, and the kernel refuses each reset while the swap stays on.
type remake struct{ z Zram }

func (remake) String() string { return "make " + zramDev + " again" }

// Apply stops the setup unit, which swaps the device off first, as the swap requires the unit. It
// swaps off a swap that is still on, resets the device itself, then waits for the start of the
// unit and of the swap.
func (c remake) Apply(ctx context.Context) error {
	setup, err := c.z.U.State(ctx, setupUnit)
	if err != nil {
		return err
	}
	if setup.Active {
		if err := c.z.U.Stop(ctx, setupUnit); err != nil {
			return err
		}
	}
	line, err := c.swapLine()
	if err != nil {
		return err
	}
	if line != "" {
		if _, err := c.z.M.RunRoot(ctx, "swapoff", "--", zramDev); err != nil {
			return err
		}
	}
	if err := c.reset(ctx); err != nil {
		return err
	}
	if err := c.z.U.Start(ctx, setupUnit); err != nil {
		return err
	}
	return c.z.U.Start(ctx, swapUnit)
}

// reset resets the device, which drops its size, resetTries times at most and resetPause apart.
func (c remake) reset(ctx context.Context) error {
	var err error
	for i := range resetTries {
		if i > 0 {
			c.z.wait(resetPause)
		}
		if _, err = c.z.M.RunRoot(ctx, generator, "--reset-device", "zram0"); err == nil {
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
	}
	return c.refused(ctx, err)
}

// refused is the error of a refused reset, which names what may hold the device open: its swap,
// as /proc/swaps lists it, and the states of its units.
func (c remake) refused(ctx context.Context, reset error) error {
	line, err := c.swapLine()
	if err != nil {
		return errors.Join(reset, err)
	}
	swap := "no line of /proc/swaps"
	if line != "" {
		swap = fmt.Sprintf("/proc/swaps line %q", line)
	}
	setup, err := c.z.U.State(ctx, setupUnit)
	if err != nil {
		return errors.Join(reset, err)
	}
	unit, err := c.z.U.State(ctx, swapUnit)
	if err != nil {
		return errors.Join(reset, err)
	}
	return fmt.Errorf("%s is still held open after %d resets, with %s, %s %s and %s %s: %w", zramDev,
		resetTries, swap, setupUnit, stateWord(setup), swapUnit, stateWord(unit), reset)
}

// swapLine returns the device's line of /proc/swaps with its columns one space apart, or "" where
// the kernel lists no swap on it.
func (c remake) swapLine() (string, error) {
	text, err := c.z.M.ReadFile("/proc/swaps")
	if err != nil {
		return "", err
	}
	for line := range strings.Lines(string(text)) {
		if f := strings.Fields(line); len(f) > 0 && f[0] == zramDev {
			return strings.Join(f, " "), nil
		}
	}
	return "", nil
}

// stateWord is the unit's ActiveState as systemctl names it: active, failed or inactive.
func stateWord(s effect.UnitState) string {
	switch {
	case s.Active:
		return "active"
	case s.Failed:
		return "failed"
	}
	return "inactive"
}

func (z Zram) wait(d time.Duration) {
	if z.Sleep != nil {
		z.Sleep(d)
		return
	}
	time.Sleep(d)
}
