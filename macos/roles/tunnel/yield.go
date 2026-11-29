package tunnel

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/netip"
	"slices"
	"strings"
	"time"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource/launchd"
	"github.com/zadykian/ws/macos/roles/tunnel/daemon/routing"
	"github.com/zadykian/ws/macos/roles/tunnel/plan"
)

// YieldWait bounds the wait for the daemons to take a yield, and yieldPoll is the time between
// the reads of their states.
const (
	YieldWait = 5 * time.Second
	yieldPoll = 100 * time.Millisecond
)

// Yielder hands networks to another owner, or takes them back, and waits for the daemons. A caller
// that goes on at once races them: the other owner's floor meets a route that still stands. It
// removes the rejects of a yield that is gone, as a daemon's reject may be another daemon's too.
type Yielder struct {
	M effect.Machine
	// Sleep waits between the reads of the states. Nil means time.Sleep.
	Sleep func(time.Duration)
}

// Yield writes nets, IPv4 networks each once, to YieldFile whole, or removes it where nets is
// empty, and signals each daemon that launchd has loaded. It returns once each state shows the
// yield, and fails after YieldWait on one that does not, or on a failed signal, naming the daemon.
//
// RejectsFile takes nets before the yield. Once every daemon took the yield, Yield deletes the
// -reject route at each network of RejectsFile that nets leaves out. A failed wait deletes none.
func (y Yielder) Yield(ctx context.Context, nets []netip.Prefix) error {
	var want []netip.Prefix
	for _, n := range nets {
		if !slices.Contains(want, n) {
			want = append(want, n)
		}
	}
	record, err := y.record()
	if err != nil {
		return err
	}
	all := slices.Clone(record)
	for _, n := range want {
		if !slices.Contains(all, n) {
			all = append(all, n)
		}
	}
	if !slices.Equal(record, all) {
		if err := y.write(ctx, RejectsFile, all); err != nil {
			return err
		}
	}
	if err := y.write(ctx, YieldFile, want); err != nil {
		return err
	}
	names, err := Installed(y.M)
	if err != nil {
		return err
	}
	var errs []error
	var signalled []Daemon
	l := launchd.Launchctl{M: y.M}
	for _, name := range names {
		d := For(name)
		if !Loaded(ctx, y.M, d.Label) {
			continue // it reads the file as it starts
		}
		if err := l.Signal(ctx, d.Label, "SIGHUP"); err != nil {
			errs = append(errs, fmt.Errorf("cannot signal system/%s, which has not read the yield", d.Label))
			continue
		}
		signalled = append(signalled, d)
	}
	if errs = append(errs, y.wait(ctx, signalled, want)...); len(errs) > 0 {
		return errors.Join(errs...)
	}
	return y.unreject(ctx, all, want)
}

// write replaces the file at path with nets, a network a line, root's and readable by all, or
// removes it for none.
func (y Yielder) write(ctx context.Context, path string, nets []netip.Prefix) error {
	if len(nets) == 0 {
		if _, err := y.M.RunRoot(ctx, "rm", "-f", path); err != nil {
			return fmt.Errorf("cannot remove %s: %w", path, err)
		}
		return nil
	}
	var text strings.Builder
	for _, n := range nets {
		fmt.Fprintln(&text, n)
	}
	if err := y.M.WriteRootFile(path, []byte(text.String()), 0o644); err != nil {
		return fmt.Errorf("cannot write %s: %w", path, err)
	}
	return nil
}

// record reads RejectsFile, none where the file is missing. ws alone writes it, so a bad line
// counts as none.
func (y Yielder) record() ([]netip.Prefix, error) {
	text, err := y.M.ReadRootFile(RejectsFile)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("cannot read %s: %w", RejectsFile, err)
	}
	nets, _ := plan.ParseYield(string(text))
	return nets, nil
}

// unreject deletes the -reject route at each network of record that want leaves out, where one
// stands, as root. macOS's route exits 0 where a delete fails, so the table read after it counts.
// The record keeps want, and each network whose reject stays, which it names.
func (y Yielder) unreject(ctx context.Context, record, want []netip.Prefix) error {
	gone := slices.DeleteFunc(slices.Clone(record), func(n netip.Prefix) bool { return slices.Contains(want, n) })
	left := slices.Clone(want)
	var errs []error
	for _, n := range routing.Standing(ctx, y.M, gone) {
		_, err := y.M.RunRoot(ctx, "route", "-q", "-n", "delete", "-inet", n.String())
		if err == nil && len(routing.Standing(ctx, y.M, []netip.Prefix{n})) == 0 {
			continue
		}
		left = append(left, n)
		errs = append(errs, fmt.Errorf("cannot remove the -reject route to %s, which the yield no longer holds", n))
	}
	if !slices.Equal(record, left) {
		errs = append(errs, y.write(ctx, RejectsFile, left))
	}
	return errors.Join(errs...)
}

// wait reads the states of pending until each shows want, and names each that does not.
func (y Yielder) wait(ctx context.Context, pending []Daemon, want []netip.Prefix) []error {
	for try := 0; ; try++ {
		pending = slices.DeleteFunc(pending, func(d Daemon) bool { return y.took(d, want) })
		if len(pending) == 0 || try == int(YieldWait/yieldPoll) || ctx.Err() != nil {
			break
		}
		if y.Sleep == nil {
			time.Sleep(yieldPoll)
		} else {
			y.Sleep(yieldPoll)
		}
	}
	var errs []error
	for _, d := range pending {
		errs = append(errs, fmt.Errorf("the daemon of %s has not taken the yield after %v; its log is %s",
			d.Name, YieldWait, d.Log))
	}
	return errs
}

// took is whether d's state shows want taken, which the daemon writes once its routes ran.
func (y Yielder) took(d Daemon, want []netip.Prefix) bool {
	text, err := y.M.ReadFile(d.State)
	if err != nil {
		return false
	}
	s, err := plan.ParseState(string(text))
	return err == nil && s.Took(want)
}
