package cli

import (
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/internal/claudecfg/claudecfgtest"
)

// partEnv returns a run of ws macos as the user of /h, on the machine m.
func partEnv(m *effecttest.Machine) func(args ...string) (int, string, string) {
	p := withEnv(fakeProcess(), map[string]string{"HOME": "/h"})
	p.Machine = m
	return func(args ...string) (int, string, string) {
		return runWs(p, append([]string{"macos"}, args...)...)
	}
}

// claude settings reads the user's file under HOME: its --check exits 1 where a rule is due, and
// the run writes the file as the user. claudecfg's tests hold what it writes.
func TestClaudeSettingsTakeTheUsersFile(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	claudecfgtest.ExpectWrite(m, "", "/h/.claude/settings.json")
	run := partEnv(m)
	if status, _, stderr := run("claude", "settings", "--check"); status != 1 || !strings.Contains(stderr, "/h/.claude/settings.json") {
		t.Fatalf("settings --check: status = %d, stderr = %q; want 1, the file due", status, stderr)
	}
	if status, _, stderr := run("claude", "settings"); status != 0 || len(m.Inputs) != 1 {
		t.Errorf("settings: status = %d, stderr = %q, inputs %d; want 0, one write", status, stderr, len(m.Inputs))
	}
}

func TestClaudeSettingsNeedHome(t *testing.T) {
	t.Parallel()
	p := withEnv(fakeProcess(), map[string]string{})
	p.Machine = effecttest.NewMachine()
	if status, _, stderr := runWs(p, "macos", "claude", "settings", "--check"); status == 0 || !strings.Contains(stderr, "HOME") {
		t.Errorf("status = %d, stderr = %q; want a failure that names HOME", status, stderr)
	}
}
