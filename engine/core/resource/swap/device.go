package swap

import (
	"context"

	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/engine/core/resource/systemd"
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
type remake struct{ z Zram }

func (remake) String() string { return "make " + zramDev + " again" }

// Apply stops the setup unit, which swaps the device off first, as the swap requires the unit. It
// resets the device itself, then waits for the start of the unit and of the swap.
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
	if _, err := c.z.M.RunRoot(ctx, generator, "--reset-device", "zram0"); err != nil {
		return err
	}
	if err := c.z.U.Start(ctx, setupUnit); err != nil {
		return err
	}
	return c.z.U.Start(ctx, swapUnit)
}
