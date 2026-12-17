package client

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/internal/e2e"
)

// again runs mise bootstrap a second time, which must call sudo not once, as a run that changes
// nothing asks no password.
func (m *mac) again(t *testing.T) {
	ctx := t.Context()
	// updates-software's keys and softwareupdate's schedule, as the second run finds them. Where
	// that unit runs again below, a read other than the unit leaves is one a daemon changed. A
	// failed read as the user, as the unit's check runs it, is a schedule that root alone can read.
	for _, key := range []string{"AutomaticDownload", "CriticalUpdateInstall", "ConfigDataInstall",
		"AutomaticallyInstallMacOSUpdates"} {
		r := joined(ctx, "defaults", "read", "/Library/Preferences/com.apple.SoftwareUpdate", key)
		t.Logf("com.apple.SoftwareUpdate %s: %s", key, r.Text())
	}
	r := joined(ctx, "softwareupdate", "--schedule")
	t.Logf("softwareupdate --schedule as the user: %s, exit %d", r.Text(), r.Code)
	t.Logf("softwareupdate --schedule as root: %s", joined(ctx, "sudo", "-n", "softwareupdate", "--schedule").Text())

	e2e.Fatal(t, m.mark())
	if err := m.setup(ctx).Exits(0); err != nil {
		e2e.Fatal(t, fmt.Errorf("the second mise bootstrap failed: %w", err))
	}
	e2e.Error(t, m.noSudo(t, "the second mise bootstrap"))
	if err := m.plan(ctx).Exits(0); err != nil {
		e2e.Error(t, fmt.Errorf("the plan: %w", err))
	}
	if err := joined(ctx, ws, "macos", "cable", "--check").Empty(); err != nil {
		e2e.Error(t, fmt.Errorf("ws macos cable --check is not in sync: %w", err))
	}
}

// github checks the units that ask GitHub. The runner holds no gh login and no browser, so they are
// off by the fact .VM. Their command still runs by hand: with no login, the login's check must
// fail at once, as it reads the login alone and asks no person.
func (m *mac) github(t *testing.T) {
	ctx := t.Context()
	for _, unit := range []string{"state/gh-login", "state/gh-auth-key", "state/gh-sign-key"} {
		e2e.Error(t, off(ctx, unit))
	}
	e2e.Error(t, failsWithin(ctx, 40*time.Second, ws, "macos", "git", "login", "--check"))
}

// status writes a preference another value than its unit's. setup's plan asks mise's status for
// what mise's plan leaves out, such as a preference, so the plan must exit 2.
func (m *mac) status(t *testing.T) {
	ctx := t.Context()
	// A boolean that macos/roles/desktop/mise.macos.toml sets to false.
	domain, key := "NSGlobalDomain", "AppleEnableSwipeNavigateWithScrolls"
	e2e.Cleanup(t, e2e.Bound, func(ctx context.Context) {
		e2e.Run(ctx, "defaults", "write", domain, key, "-bool", "false")
	})
	e2e.Fatal(t, e2e.Run(ctx, "defaults", "write", domain, key, "-bool", "true").Exits(0))
	plan := m.plan(ctx)
	if err := plan.Exits(2); err != nil {
		e2e.Error(t, fmt.Errorf("the plan with %s true: %w", key, err))
	} else if !differs(plan.Stdout, key) {
		e2e.Error(t, fmt.Errorf("the plan with %s true printed no row of mise's status that says it differs", key))
	}
	e2e.Fatal(t, e2e.Run(ctx, "defaults", "write", domain, key, "-bool", "false").Exits(0))
	if err := m.plan(ctx).Exits(0); err != nil {
		e2e.Error(t, fmt.Errorf("the plan with %s back at false: %w", key, err))
	}
}

// differs holds where a line of the plan names the key and says that it differs.
func differs(plan, key string) bool {
	for line := range strings.Lines(plan) {
		if strings.Contains(line, key) && strings.Contains(line, "differs") {
			return true
		}
	}
	return false
}

// converged checks the Mac converged: one more mise bootstrap must change nothing, and call sudo
// not once.
func (m *mac) converged(t *testing.T) {
	ctx := t.Context()
	e2e.Fatal(t, m.mark())
	if err := m.setup(ctx).Exits(0); err != nil {
		e2e.Fatal(t, fmt.Errorf("the last mise bootstrap failed: %w", err))
	}
	e2e.Error(t, m.noSudo(t, "the last mise bootstrap"))
	if err := m.plan(ctx).Exits(0); err != nil {
		e2e.Error(t, fmt.Errorf("the last plan: %w", err))
	}
	if err := m.mise("dot", "status", "--missing").Run(ctx).Exits(0); err != nil {
		e2e.Error(t, fmt.Errorf("mise dot status --missing: %w", err))
	}
}
