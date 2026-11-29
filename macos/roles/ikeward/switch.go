package ikeward

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/netip"
	"time"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/internal/ikewardinstall"
	"github.com/zadykian/ws/macos/roles/tunnel"
)

// statusOff is the exit status of ikeward's status where the VPN is off.
const statusOff = 5

// Switch turns ikeward's VPN on and off, as the user, by sudo. Its order keeps each range under a
// route or a floor: the daemons yield only once ikeward's floors may stand, and take the ranges
// back before the floors go.
type Switch struct {
	M effect.Machine
	// Out takes the report of Show, and ikeward's status where on reads it and stops.
	Out io.Writer
	// Sleep waits between the reads of the daemons' states. Nil means time.Sleep.
	Sleep func(time.Duration)
}

// On turns an off VPN on. Unless force, the guard reads the daemon of name, the server
// that holds the keys. The daemons yield floors, and ikeward's on runs. A failed yield or on goes
// back by Off, on a context that no Ctrl-C ends.
func (s Switch) On(ctx context.Context, name string, floors []string, force bool) error {
	nets := make([]netip.Prefix, 0, len(floors))
	for _, f := range floors {
		n, err := netip.ParsePrefix(f)
		if err != nil {
			return fmt.Errorf("the floor '%s' of %s is no network: mend WS_IKEWARD_FLOORS", f, name)
		}
		nets = append(nets, n)
	}
	on, err := s.status(ctx)
	if err != nil || on {
		return err
	}
	if !force {
		r, err := Guard(ctx, s.M, name)
		if err != nil {
			return err
		}
		if !r.Passes {
			return errors.New(r.Why)
		}
	}
	if err := s.yielder().Yield(ctx, nets); err != nil {
		return s.back(ctx, fmt.Errorf("cannot yield the floors to ikeward: %w", err))
	}
	if err := ctx.Err(); err != nil {
		return s.back(ctx, err)
	}
	// A Ctrl-C ends exec's sudo by a kill and leaves ikeward running, which the way back would race.
	// So ikeward's on ends by itself: it gets the Ctrl-C too, from the terminal.
	if err := s.M.Pass(context.WithoutCancel(ctx), true, ikewardinstall.Binary, "on"); err != nil {
		return s.back(ctx, fmt.Errorf("ikeward on: %w: where WS_IKEWARD_FLOORS changed since the install, run ws "+
			"macos ikeward install, then on, as on sets the floors that install gave ikeward", err))
	}
	return nil
}

// status reports whether ikeward's VPN is on, from its status: 0 on, 5 off. Any other is failing:
// it prints ikeward's output, and fails with what to run. A Ctrl-C at sudo's prompt ends the call
// with sudo's 1 or a kill. The VPN stays as it stood, so the context's error comes first.
func (s Switch) status(ctx context.Context) (bool, error) {
	out, err := s.M.RunRoot(ctx, ikewardinstall.Binary, "status")
	if cerr := ctx.Err(); cerr != nil {
		return false, cerr
	}
	switch exitOf(err) {
	case 0:
		_, err = fmt.Fprintln(s.Out, "ikeward's VPN is on already: on changes nothing")
		return true, err
	case statusOff:
		return false, nil
	}
	_, _ = s.Out.Write(out)
	mend, merr := s.mend()
	if merr != nil {
		return false, errors.Join(err, merr)
	}
	return false, fmt.Errorf("ikeward status: %w, so the VPN is failing: %s", err, mend)
}

// mend says what to run where ikeward's status is failing: install where ConfDir is missing, as
// ikeward then holds no profile, and off, then on, where it stands.
func (s Switch) mend() (string, error) {
	if _, err := s.M.Stat(ConfDir); errors.Is(err, fs.ErrNotExist) {
		return "ikeward holds no profile, as " + ConfDir + " is missing: run ws macos ikeward install", nil
	} else if err != nil {
		return "", fmt.Errorf("cannot stat %s: %w", ConfDir, err)
	}
	return "run ws macos ikeward off, then on", nil
}

// back runs Off after a failed on, and fails with on's error, and with Off's where it fails too.
func (s Switch) back(ctx context.Context, err error) error {
	if off := s.Off(context.WithoutCancel(ctx)); off != nil {
		return errors.Join(err, fmt.Errorf("the way back failed too: %w", off))
	}
	return err
}

// Off turns the VPN off from any state that on leaves. ikeward's off keeps its floors, the daemons
// take the ranges back, then the Yielder and a last off remove the floors. It stops at a failed
// step, so no range goes in clear, and each step may run again.
func (s Switch) Off(ctx context.Context) error {
	return s.off(ctx, "ws macos ikeward off")
}

// off is Off, whose errors name again, the command that runs its steps again.
func (s Switch) off(ctx context.Context, again string) error {
	if err := s.M.Pass(ctx, true, ikewardinstall.Binary, "off", "--keep-floors"); err != nil {
		return fmt.Errorf("ikeward off --keep-floors: %w: the floors and the yield stay: run %s again", err, again)
	}
	if err := s.yielder().Yield(ctx, nil); err != nil {
		// A daemon that routed its network again took the floor at its prefix, which is its reject.
		return fmt.Errorf("cannot take the floors back from ikeward: %w: the floors stay where a daemon "+
			"has not routed its networks again: run %s again", err, again)
	}
	if err := s.M.Pass(ctx, true, ikewardinstall.Binary, "off"); err != nil {
		return fmt.Errorf("ikeward off: %w: run %s again", err, again)
	}
	return nil
}

func (s Switch) yielder() tunnel.Yielder { return tunnel.Yielder{M: s.M, Sleep: s.Sleep} }
