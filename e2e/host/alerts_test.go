package host

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/internal/e2e"
)

// The real machine's check 36. The host's bot hears a unit that systemd made for one command. The
// doctor's unit hears a service of ws's that stopped.

const (
	// trialUnit is the transient unit that a signal kills.
	trialUnit = "ws-trial-notify.service"
	// doctorRun bounds a run of the doctor's unit, whose checks run at once and take 2 minutes each at most.
	doctorRun = 3 * time.Minute
	// sentBound bounds the wait for the fake's message.
	sentBound = 30 * time.Second
)

// transient kills a transient unit by a signal: the host's drop-in reaches it too, and the
// notifier sends systemd's result.
func (w *secretsWork) transient(t *testing.T, b *notifyBot) {
	t.Helper()
	ctx := t.Context()
	// Without the flag, systemd would expand the command as an ExecStart=, which turns $$ into a lone
	// $, and sh would kill nothing and exit 1.
	e2e.Fatal(t, e2e.Run(ctx, "systemd-run", "--expand-environment=no", "--unit="+trialUnit, "-p", "Restart=no",
		"sh", "-c", "kill -KILL $$").Exits(0))
	e2e.Check(t, "36 a transient unit killed by a signal sends one message", func(ctx context.Context) error {
		return e2e.Poll(ctx, sentBound, e2e.Step, b.took(1, w.host+": "+trialUnit+" failed (signal)"))
	})
	// A unit that never failed has nothing to reset.
	_ = e2e.Run(ctx, "systemctl", "reset-failed", trialUnit)
}

// stoppedUnit runs the doctor's unit with the check units on, while ws-doctor.timer, which the
// doctor's service keeps running, stands stopped for the cases. Then it starts the timer, and the
// next run passes.
func (w *secretsWork) stoppedUnit(t *testing.T, b *notifyBot) {
	t.Helper()
	local, err := os.ReadFile(notifyLocal)
	e2e.Fatal(t, err)
	checks := withoutTable(string(local), "[doctor.checks.units]")
	e2e.Fatal(t, os.WriteFile(notifyLocal, []byte(checks), 0o644)) //nolint:gosec // mise reads it, as the tree's own files
	passes := func() int {
		return b.count(func(s string) bool { return s == w.host+": the doctor passes again" })
	}
	before := passes()
	doctorUnit := func(ctx context.Context) error {
		return e2e.Cmd{Args: []string{"systemctl", "start", "ws-doctor.service"}, Bound: doctorRun}.Run(ctx).Exits(0)
	}
	e2e.Must(t, "36 the doctor's unit names units on a stopped service, then passes", func(ctx context.Context) error {
		if err := doctorUnit(ctx); err != nil {
			return err
		}
		if err := e2e.Poll(ctx, sentBound, e2e.Step, func(context.Context) error {
			got := b.count(func(s string) bool {
				return strings.HasPrefix(s, w.host+": the doctor fails:\n") && strings.Contains(s, "\n- units (ws-doctor.timer is not active")
			})
			return e2e.Equal(got, 1)
		}); err != nil {
			return fmt.Errorf("a fail that names units: %w", err)
		}
		if err := e2e.Run(ctx, "systemctl", "start", "ws-doctor.timer").Exits(0); err != nil {
			return err
		}
		if err := doctorUnit(ctx); err != nil {
			return err
		}
		return e2e.Poll(ctx, sentBound, e2e.Step, func(context.Context) error { return e2e.Equal(passes(), before+1) })
	})
}

// withoutTable gives the TOML text less the table of the header, up to the next header.
func withoutTable(text, header string) string {
	var kept strings.Builder
	in := false
	for line := range strings.Lines(text) {
		if strings.HasPrefix(line, "[") {
			in = strings.TrimSpace(line) == header
		}
		if !in {
			kept.WriteString(line)
		}
	}
	return kept.String()
}

func TestWithoutTable(t *testing.T) {
	t.Parallel()
	text := "[a]\nx = 1\n[doctor.checks.units]\nrun = \"true\"\nos = [\"macos\"]\n[b]\ny = 2\n"
	if got, want := withoutTable(text, "[doctor.checks.units]"), "[a]\nx = 1\n[b]\ny = 2\n"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
