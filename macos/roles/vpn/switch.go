package vpn

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/zadykian/ws/engine/core/effect"
)

// SwitchWait is how long on and off wait for the service to reach their state, as scutil's start
// and stop return at once.
const SwitchWait = 30 * time.Second

// The exit codes of Show.
const (
	StatusOn      = 0
	StatusFailing = 1
	StatusOff     = 5
)

// The states that scutil --nc status prints on its first line.
const (
	connected    = "Connected"
	disconnected = "Disconnected"
)

// Switch turns the VPN of the server called Name on and off by scutil, as the user: the menu bar's
// switch asks no password either. Sleep and Now are as Install's.
type Switch struct {
	M    effect.Machine
	Out  io.Writer
	Name string
	// Sleep waits between the reads of the state, and fails where ctx ends. Nil means a timer.
	Sleep func(ctx context.Context, d time.Duration) error
	// Now is the wait's clock. Nil means time.Now.
	Now func() time.Time
}

// state reads the service's state, scutil's first line, and its whole output.
func (s Switch) state(ctx context.Context) (string, []byte, error) {
	out, err := s.M.Run(ctx, "scutil", "--nc", "status", Service(s.Name))
	if err != nil {
		return "", out, fmt.Errorf("scutil --nc status %q: %w", Service(s.Name), err)
	}
	first, _, _ := strings.Cut(strings.TrimSpace(string(out)), "\n")
	return strings.TrimSpace(first), out, nil
}

// On starts the service and waits for Connected. A start that does not connect in SwitchWait, or
// that a Ctrl-C stops, goes back by a stop, on a context that no Ctrl-C ends.
func (s Switch) On(ctx context.Context) error {
	state, _, err := s.state(ctx)
	if err != nil {
		return err
	}
	if state == connected {
		_, err := fmt.Fprintf(s.Out, "the VPN %q is on already: on changes nothing\n", Service(s.Name))
		return err
	}
	if _, err := s.M.Run(ctx, "scutil", "--nc", "start", Service(s.Name)); err != nil {
		return fmt.Errorf("scutil --nc start %q: %w: run ws macos vpn on again", Service(s.Name), err)
	}
	if err := s.wait(ctx, connected); err != nil {
		if _, stop := s.M.Run(context.WithoutCancel(ctx), "scutil", "--nc", "stop", Service(s.Name)); stop != nil {
			return errors.Join(err, fmt.Errorf("the way back failed too: scutil --nc stop %q: %w: run ws macos "+
				"vpn off", Service(s.Name), stop))
		}
		return fmt.Errorf("%w: on stopped the VPN again", err)
	}
	_, err = fmt.Fprintf(s.Out, "the VPN %q is on\n", Service(s.Name))
	return err
}

// Off stops the service and waits for Disconnected. It may run again.
func (s Switch) Off(ctx context.Context) error {
	state, _, err := s.state(ctx)
	if err != nil {
		return err
	}
	if state == disconnected {
		_, err := fmt.Fprintf(s.Out, "the VPN %q is off already: off changes nothing\n", Service(s.Name))
		return err
	}
	if _, err := s.M.Run(ctx, "scutil", "--nc", "stop", Service(s.Name)); err != nil {
		return fmt.Errorf("scutil --nc stop %q: %w: run ws macos vpn off again", Service(s.Name), err)
	}
	if err := s.wait(ctx, disconnected); err != nil {
		return fmt.Errorf("%w: run ws macos vpn off again", err)
	}
	_, err = fmt.Fprintf(s.Out, "the VPN %q is off\n", Service(s.Name))
	return err
}

// wait reads the state until it reads want, the context ends or SwitchWait passes.
func (s Switch) wait(ctx context.Context, want string) error {
	now, sleep := s.Now, s.Sleep
	if now == nil {
		now = time.Now
	}
	if sleep == nil {
		sleep = timer
	}
	start := now()
	for {
		state, _, err := s.state(ctx)
		if err != nil {
			return err
		}
		if state == want {
			return nil
		}
		if now().Sub(start) >= SwitchWait {
			return fmt.Errorf("the VPN %q is %s, not %s, after %v", Service(s.Name), state, want, SwitchWait)
		}
		if err := sleep(ctx, poll); err != nil {
			return fmt.Errorf("stopped while the VPN %q was %s: %w", Service(s.Name), state, err)
		}
	}
}

// Show prints the service's state and scutil's report. It returns StatusOn for Connected,
// StatusOff for Disconnected, and StatusFailing for any other, as while the VPN connects.
func (s Switch) Show(ctx context.Context) (int, error) {
	state, out, err := s.state(ctx)
	if err != nil {
		return StatusFailing, err
	}
	code, label := StatusFailing, strings.ToLower(state)
	switch state {
	case connected:
		code, label = StatusOn, "on"
	case disconnected:
		code, label = StatusOff, "off"
	}
	_, err = fmt.Fprintf(s.Out, "the VPN %q: %s\n%s\n", Service(s.Name), label, strings.TrimSpace(string(out)))
	return code, err
}
