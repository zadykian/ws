package cli

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os/exec"
	"strings"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/update"
	"github.com/zadykian/ws/internal/setup"
	"github.com/zadykian/ws/ubuntu/roles/incus"
	"github.com/zadykian/ws/ubuntu/values"
	"github.com/zadykian/ws/ubuntu/work"
)

// busy returns an error that names each piece of the report's work, or nil where none runs. A probe
// that only failed gives its fault, which may last until a new ws mends it.
func busy(r work.Report) error {
	if len(r.Items) == 0 && r.Err != nil {
		return fmt.Errorf("ws cannot tell whether work runs here, which a new ws or its tree may cut: %w\n"+
			"mend that and run this again, or pass --%s", r.Err, enginecli.CutWorkFlag)
	}
	lines := workLines(r)
	if len(lines) == 0 {
		return nil
	}
	return fmt.Errorf("work runs here, which a new ws or its tree may cut:\n%s\nrun this again once that ends, or pass --%s",
		strings.Join(lines, "\n"), enginecli.CutWorkFlag)
}

// guestBusy returns busy's error of the guest's own work where its setup brings it a new ws, or
// where a read cannot tell.
func guestBusy(ctx context.Context, m effect.Machine, socket, name string) error {
	if other, err := (incus.Exec{M: m, Name: name}).HoldsOtherWS(ctx); err == nil && !other {
		return nil
	}
	all, err := incus.Instances(ctx, m)
	if err != nil {
		return busy(work.Report{Err: err})
	}
	init := 0
	for _, i := range all {
		if i.Name == name {
			init = i.State.PID
		}
	}
	return busy(work.GuestOnHost(ctx, m, socket, name, init))
}

// hostBusy returns busy's error of the host's work, its guests' and its forks', where the setup of
// tree brings a new ws. The guard passes the tree first, as root then reads each file of it, and a
// tree that the setup refuses fails before any question of work. socket is the fork service's.
func hostBusy(ctx context.Context, m effect.Machine, guard setup.Guard, tree setup.Tree, socket string) error {
	if _, err := guard.Plan(ctx); err != nil {
		return err
	}
	brings, err := bringsWS(ctx, m, tree)
	if err != nil || !brings {
		return err
	}
	return busy(work.Host(ctx, m, socket))
}

// bringsWS reports whether the host's setup brings a new ws to the fork service or a guest that
// runs, or replaces the tree. A tree that the setup refuses is its error. Any other read that
// fails counts as a new ws, as the setup may mend it and go on.
func bringsWS(ctx context.Context, m effect.Machine, tree setup.Tree) (bool, error) {
	moves, err := tree.Moves()
	if err != nil {
		return false, err
	}
	if moves || serviceRunsOther(ctx, m) {
		return true, nil
	}
	h, err := values.LoadHost(m, hostVars)
	if err != nil {
		return true, nil //nolint:nilerr // the setup itself reports a file that it cannot load
	}
	for _, g := range h.Incus.Guests {
		other, err := incus.Exec{M: m, Name: g.Name}.HoldsOtherWS(ctx)
		if errors.Is(err, exec.ErrNotFound) {
			return false, nil // A host before its first setup has no Incus.
		}
		if err != nil || other {
			return true, nil //nolint:nilerr // a guest that ws cannot ask counts as one of another ws
		}
	}
	return false, nil
}

// serviceRunsOther reports whether the fork service runs another file than the installed ws, as its
// unit's live reads it. One that does not run holds no work.
func serviceRunsOther(ctx context.Context, m effect.Machine) bool {
	out, err := m.Run(ctx, "systemctl", "show", "-P", "MainPID", "ws-forks.service")
	if err != nil {
		return true
	}
	pid := strings.TrimSpace(string(out))
	if pid == "0" {
		return false
	}
	exe, err := m.Stat("/proc/" + pid + "/exe")
	if errors.Is(err, fs.ErrNotExist) {
		return false
	}
	return err != nil || exe.Link != update.File
}
