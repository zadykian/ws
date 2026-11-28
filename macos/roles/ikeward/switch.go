package ikeward

import (
	"context"
	"fmt"
	"io"
	"time"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/internal/ikewardinstall"
	"github.com/zadykian/ws/macos/roles/tunnel"
)

// Switch turns ikeward's VPN on and off, as the user, by sudo. Its order keeps each range under a
// route or a floor: the daemons yield only once ikeward's floors may stand, and take the ranges
// back before the floors go.
type Switch struct {
	M effect.Machine
	// Out takes ikeward's status where on reads it and stops.
	Out io.Writer
	// Sleep waits between the reads of the daemons' states. Nil means time.Sleep.
	Sleep func(time.Duration)
}

// Off turns the VPN off from any state that on leaves. ikeward's off keeps its floors, the daemons
// take the ranges back, and a last off removes the floors left. It stops at a failed step, so no
// range goes in clear, and each step may run again.
func (s Switch) Off(ctx context.Context) error {
	if err := s.M.Pass(ctx, true, ikewardinstall.Binary, "off", "--keep-floors"); err != nil {
		return fmt.Errorf("ikeward off --keep-floors: %w: the floors and the yield stay: run ws macos ikeward "+
			"off again", err)
	}
	if err := s.yielder().Yield(ctx, nil); err != nil {
		return fmt.Errorf("cannot take the floors back from ikeward: %w: ikeward's floors stay: run ws macos "+
			"ikeward off again", err)
	}
	if err := s.M.Pass(ctx, true, ikewardinstall.Binary, "off"); err != nil {
		return fmt.Errorf("ikeward off: %w: run ws macos ikeward off again", err)
	}
	return nil
}

func (s Switch) yielder() tunnel.Yielder { return tunnel.Yielder{M: s.M, Sleep: s.Sleep} }
