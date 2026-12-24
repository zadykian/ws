//go:build linux

package units

import (
	"context"
	"fmt"
	"slices"

	"github.com/coreos/go-systemd/v22/dbus"

	"github.com/zadykian/ws/engine/core/effect"
)

// OSUnits is the effect.Units of the machine that ws runs on, over systemd's D-Bus on the system
// bus. An upgrade may re-exec systemd amid a job that ws waits for. systemd then finds the waiter
// again on this bus, but closes its own socket, on which root's systemctl waits.
type OSUnits struct{}

// enabledFileStates are the states of a unit file that boot starts it in, or needs no enabling in.
var enabledFileStates = []string{"enabled", "enabled-runtime", "static", "alias", "generated", "transient", "indirect"}

// manager is what State reads of systemd.
type manager interface {
	// fileState is UnitFileState, which names an instance's link: no unit file list does.
	fileState(ctx context.Context, name string) (string, error)
	units(ctx context.Context, name string) ([]dbus.UnitStatus, error)
	needsReload(ctx context.Context, name string) (bool, error)
}

// bus is the manager over D-Bus.
type bus struct{ c *dbus.Conn }

func (b bus) fileState(ctx context.Context, name string) (string, error) {
	p, err := b.c.GetUnitPropertyContext(ctx, name, "UnitFileState")
	if err != nil {
		return "", err
	}
	s, _ := p.Value.Value().(string)
	return s, nil
}

func (b bus) units(ctx context.Context, name string) ([]dbus.UnitStatus, error) {
	return b.c.ListUnitsByNamesContext(ctx, []string{name})
}

func (b bus) needsReload(ctx context.Context, name string) (bool, error) {
	p, err := b.c.GetUnitPropertyContext(ctx, name, "NeedDaemonReload")
	if err != nil {
		return false, err
	}
	v, _ := p.Value.Value().(bool)
	return v, nil
}

// activeStates are the states of a unit that runs, as systemd's manual defines them. sshd tells
// systemd that it reloads only after ExecReload's kill, so ssh.service reads "reloading" for some
// milliseconds past the end of the reload's job.
var activeStates = []string{"active", "reloading", "refreshing"}

func unitState(fileState string, units []dbus.UnitStatus, name string) effect.UnitState {
	s := effect.UnitState{Enabled: slices.Contains(enabledFileStates, fileState)}
	for _, u := range units {
		if u.Name == name {
			s.Active, s.Failed = slices.Contains(activeStates, u.ActiveState), u.ActiveState == "failed"
		}
	}
	return s
}

func readState(ctx context.Context, m manager, name string) (effect.UnitState, error) {
	file, err := m.fileState(ctx, name)
	if err != nil {
		return effect.UnitState{}, err
	}
	units, err := m.units(ctx, name)
	if err != nil {
		return effect.UnitState{}, err
	}
	s := unitState(file, units, name)
	if len(units) == 0 {
		return s, nil
	}
	s.NeedsReload, err = m.needsReload(ctx, name)
	return s, err
}

// State asks systemd for the unit's file and for its active state.
func (OSUnits) State(ctx context.Context, name string) (effect.UnitState, error) {
	if err := effect.CheckUnitName("state", name); err != nil {
		return effect.UnitState{}, err
	}
	c, err := dbus.NewSystemConnectionContext(ctx)
	if err != nil {
		return effect.UnitState{}, err
	}
	defer c.Close()
	return readState(ctx, bus{c}, name)
}

// Enable enables the units' files, and reloads systemd, as systemctl does: D-Bus alone leaves every
// unit reporting NeedDaemonReload, so a run would plan a reload that it cannot clear.
func (OSUnits) Enable(ctx context.Context, names ...string) error {
	for _, n := range names {
		if err := effect.CheckUnitName("enable", n); err != nil {
			return err
		}
	}
	c, err := dbus.NewSystemConnectionContext(ctx)
	if err != nil {
		return err
	}
	defer c.Close()
	if _, _, err = c.EnableUnitFilesContext(ctx, names, false, false); err != nil {
		return err
	}
	return c.ReloadContext(ctx)
}

// Disable disables the units' files, and reloads systemd, as Enable does.
func (OSUnits) Disable(ctx context.Context, names ...string) error {
	for _, n := range names {
		if err := effect.CheckUnitName("disable", n); err != nil {
			return err
		}
	}
	c, err := dbus.NewSystemConnectionContext(ctx)
	if err != nil {
		return err
	}
	defer c.Close()
	if _, err = c.DisableUnitFilesContext(ctx, names, false); err != nil {
		return err
	}
	return c.ReloadContext(ctx)
}

// Start starts the unit, replacing the jobs that conflict, and waits for the job.
func (OSUnits) Start(ctx context.Context, name string) error {
	if err := effect.CheckUnitName("start", name); err != nil {
		return err
	}
	return job(ctx, name, func(c *dbus.Conn) startFunc { return c.StartUnitContext })
}

// Restart restarts the unit and waits for the job.
func (OSUnits) Restart(ctx context.Context, name string) error {
	if err := effect.CheckUnitName("restart", name); err != nil {
		return err
	}
	return job(ctx, name, func(c *dbus.Conn) startFunc { return c.RestartUnitContext })
}

// Reload asks the unit to read its configuration again and waits for the job.
func (OSUnits) Reload(ctx context.Context, name string) error {
	if err := effect.CheckUnitName("reload", name); err != nil {
		return err
	}
	return job(ctx, name, func(c *dbus.Conn) startFunc { return c.ReloadUnitContext })
}

// Stop stops the unit and waits for the job.
func (OSUnits) Stop(ctx context.Context, name string) error {
	if err := effect.CheckUnitName("stop", name); err != nil {
		return err
	}
	return job(ctx, name, func(c *dbus.Conn) startFunc { return c.StopUnitContext })
}

type startFunc func(ctx context.Context, name, mode string, ch chan<- string) (int, error)

func job(ctx context.Context, name string, method func(*dbus.Conn) startFunc) error {
	c, err := dbus.NewSystemConnectionContext(ctx)
	if err != nil {
		return err
	}
	defer c.Close()
	done := make(chan string, 1)
	if _, err := method(c)(ctx, name, "replace", done); err != nil {
		return err
	}
	select {
	case result := <-done:
		if result != "done" {
			return fmt.Errorf("systemd job for %s ended %s", name, result)
		}
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// ResetFailed clears the unit's failed state.
func (OSUnits) ResetFailed(ctx context.Context, name string) error {
	if err := effect.CheckUnitName("reset-failed", name); err != nil {
		return err
	}
	c, err := dbus.NewSystemConnectionContext(ctx)
	if err != nil {
		return err
	}
	defer c.Close()
	return c.ResetFailedUnitContext(ctx, name)
}

// DaemonReload makes systemd read the unit files again.
func (OSUnits) DaemonReload(ctx context.Context) error {
	c, err := dbus.NewSystemConnectionContext(ctx)
	if err != nil {
		return err
	}
	defer c.Close()
	return c.ReloadContext(ctx)
}
