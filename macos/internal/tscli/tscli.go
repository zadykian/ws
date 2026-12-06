// Package tscli runs the command line of Tailscale's app on the Mac, as the user. The app's
// system extension does the work, so the command line needs no root.
package tscli

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/internal/tailnet"
)

// CLI is the app's command line, which the cask installs.
const CLI = "/Applications/Tailscale.app/Contents/MacOS/Tailscale"

// answerWait bounds a run of the command line. A running node answers at once. An app that was
// never opened, or whose extension is not allowed, gives no answer and never exits.
const answerWait = 5 * time.Second

// Command is the program and arguments that a run of the command line passes to the machine.
// TAILSCALE_BE_CLI makes the binary the command line where no terminal is there, as it may open
// the app's window else. A fake machine keys its answers by it, as tsclitest does.
func Command(args ...string) (string, []string) {
	return "env", append([]string{"TAILSCALE_BE_CLI=1", CLI}, args...)
}

// run runs the command line. An error names the arguments, never the output, as debug prefs prints
// the node's keys. A non-zero exit returns its output with the error.
func run(ctx context.Context, m effect.Machine, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, answerWait)
	defer cancel()
	name, argv := Command(args...)
	out, err := m.Run(ctx, name, argv...)
	if err != nil && errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return nil, fmt.Errorf("tailscale %s: no answer in %s", args[0], answerWait)
	}
	if err != nil {
		return out, fmt.Errorf("tailscale %s: %w", args[0], err)
	}
	return out, nil
}

// Status returns the node's state. It fails where the app is not running or its extension is not
// allowed, as the command line then gives no JSON or no answer. A logged-out app that exits
// non-zero and says its state in JSON all the same gives that state.
func Status(ctx context.Context, m effect.Machine) (tailnet.Status, error) {
	out, err := run(ctx, m, "status", "--json")
	return tailnet.ParseStatus(out, err)
}

// ReadPrefs returns the node's settings by debug prefs. It fails where the app lacks one that ws
// reads.
func ReadPrefs(ctx context.Context, m effect.Machine) (tailnet.Prefs, error) {
	out, err := run(ctx, m, "debug", "prefs")
	if err != nil {
		return tailnet.Prefs{}, err
	}
	return tailnet.ParsePrefs(out)
}

// Set runs tailscale set with args, which change the named settings alone.
func Set(ctx context.Context, m effect.Machine, args ...string) error {
	_, err := run(ctx, m, append([]string{"set"}, args...)...)
	return err
}
