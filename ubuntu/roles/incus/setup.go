package incus

import (
	"context"
	"errors"
	"fmt"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
)

// wsInGuest is where the host puts ws's binary in a guest: the path of a host's own.
const wsInGuest = "/usr/local/bin/ws"

// planScript plans the guest's own setup, with the flags after the path of ws, $1. It exits with
// Missing where the guest holds no ws.
const planScript = `test -x "$1" || exit 3; ws=$1; shift; exec "$ws" ubuntu guest setup --plan "$@"`

// Setup runs ws ubuntu guest setup in a guest, with the ws that the host pushed. Its plan is the
// guest's own, ws ubuntu guest setup --plan, so that a second run finds nothing due where the
// guest is in sync. A guest that does not run, or holds no ws, is due.
type Setup struct {
	M    effect.Machine
	Name string
	// Force plans the run whatever the guest's plan says, as ws ubuntu host guests setup asks.
	Force bool
	// InPlace runs the guest's setup with --in-place, on the tree that Tree pushed.
	InPlace bool
	// Out shows what the guest's setup prints, which keeps no control character.
	Out effect.Out
}

// Plan reads the guest's plan once its boot is over.
func (s Setup) Plan(ctx context.Context) ([]resource.Change, error) {
	if s.Force {
		return []resource.Change{run{s}}, nil
	}
	guest := Exec{M: s.M, Name: s.Name}
	up, err := guest.Runs(ctx)
	if err != nil || !up {
		return []resource.Change{run{s}}, err
	}
	if err := guest.WaitReady(ctx); err != nil {
		return nil, err
	}
	_, err = guest.Script(ctx, Plan, planScript, append([]string{wsInGuest}, s.flags()...)...)
	var exit *Exit
	if errors.Is(err, errMissing) || errors.As(err, &exit) && exit.Code == 2 {
		return []resource.Change{run{s}}, nil
	}
	return nil, err
}

// flags are the setup's flags, which its plan takes too.
func (s Setup) flags() []string {
	var flags []string
	if s.InPlace {
		flags = append(flags, "--in-place")
	}
	return flags
}

type run struct{ s Setup }

func (c run) String() string {
	return fmt.Sprintf("run ws ubuntu guest setup in the guest %s", c.s.Name)
}

func (c run) Apply(ctx context.Context) error {
	guest := Exec{M: c.s.M, Name: c.s.Name}
	if err := guest.WaitReady(ctx); err != nil {
		return err
	}
	lines, ok := c.s.M.(effect.Lines)
	if !ok {
		return errors.New("this machine cannot filter what a guest prints")
	}
	args := append([]string{"exec", c.s.Name, "--", wsInGuest, "ubuntu", "guest", "setup"}, c.s.flags()...)
	show := func(line string) bool {
		c.s.Out.Raw("%s", printable(line))
		return true
	}
	return guest.within(ctx, setupRun, func(ctx context.Context) error {
		return lines.PassLines(ctx, nil, show, "incus", args...)
	})
}
