package swap

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/engine/core/resource/file"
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
		// The unit plans the reload that a run which ended early still owes: the remake needs stopText.
		cs, err := systemd.Unit{M: d.z.M, U: d.z.U, Name: setupUnit}.Plan(ctx)
		return append(cs, remake{d.z}), err
	}
	return resource.Joined{
		systemd.Unit{M: d.z.M, U: d.z.U, Name: setupUnit, Run: systemd.Running},
		systemd.Unit{M: d.z.M, U: d.z.U, Name: swapUnit, Run: systemd.Running},
	}.Plan(ctx)
}

// stopText is the drop-in of stopPath. The kernel refuses the reset of the package's stop while
// udev probes the device, which it does as soon as the swap goes off (#2476).
var stopText = file.Header("#") + `
# udev may hold the device open as the unit stops, and the reset then fails. The - keeps the unit
# from failing too: OnFailure= would pull the swap back in, on a device that kept its size.
[Service]
ExecStop=
ExecStop=-` + generator + ` --reset-device zram0
`

// remake makes the device again, and never by a restart of its setup unit. The kernel gives a size
// to a reset device alone, and at times refuses the unit's own reset (stopText).
//
// A machine may boot with a swap on the device that no unit owns, as GitHub's AWS runners do
// (#2390). No stop swaps it off, and the kernel refuses each reset while the swap stays on.
type remake struct{ z Zram }

func (remake) String() string { return "make " + zramDev + " again" }

// Apply resets the device, then waits for the start of the setup unit and of the swap. A start
// that met the old size failed, and may have used up systemd's limit of starts: the reset of the
// unit's failure clears it.
func (c remake) Apply(ctx context.Context) error {
	if err := c.reset(ctx); err != nil {
		return err
	}
	setup, err := c.z.U.State(ctx, setupUnit)
	if err != nil {
		return err
	}
	if setup.Failed {
		if err := c.z.U.ResetFailed(ctx, setupUnit); err != nil {
			return err
		}
	}
	if err := c.z.U.Start(ctx, setupUnit); err != nil {
		return err
	}
	return c.z.U.Start(ctx, swapUnit)
}

// reset tries to reset the device, resetTries times at most and resetPause apart, past udev's
// probe. Any other unit's start pulls a stopped swap back in, through sysinit.target and
// swap.target, and may cancel the stop. So each try swaps the device off first.
func (c remake) reset(ctx context.Context) error {
	var refusal error
	for i := range resetTries {
		if i > 0 {
			c.z.wait(resetPause)
		}
		if refusal = c.try(ctx); refusal == nil {
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
	}
	return c.refused(ctx, refusal)
}

// try stops the setup unit, which swaps the device off first, as the swap requires the unit. It
// swaps off a swap that is still on, then resets the device, which drops its size.
func (c remake) try(ctx context.Context) error {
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
	_, err = c.z.M.RunRoot(ctx, generator, "--reset-device", "zram0")
	return err
}

// refused is the error of the last try, which names what may hold the device open: its swap, as
// /proc/swaps lists it, and the states of its units.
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
	return fmt.Errorf("%s is not reset after %d tries, with %s, %s %s and %s %s: %w", zramDev,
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
