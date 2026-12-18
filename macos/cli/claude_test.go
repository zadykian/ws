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

func TestClaudeCommandsNeedHome(t *testing.T) {
	t.Parallel()
	p := withEnv(fakeProcess(), map[string]string{})
	p.Machine = effecttest.NewMachine()
	for _, name := range []string{"settings", "plugins"} {
		if status, _, stderr := runWs(p, "macos", "claude", name, "--check"); status == 0 || !strings.Contains(stderr, "HOME") {
			t.Errorf("%s: status = %d, stderr = %q; want a failure that names HOME", name, status, stderr)
		}
	}
}

// claude plugins, with no claude on the Mac, has nothing to do until the apps' run installs it.
func TestClaudePluginsWithoutClaudeAreDone(t *testing.T) {
	t.Parallel()
	run := partEnv(effecttest.NewMachine())
	if status, stdout, stderr := run("claude", "plugins", "--check"); status != 0 || stdout != "" || stderr != "" {
		t.Errorf("plugins --check: status = %d, stdout %q, stderr %q; want 0 and quiet", status, stdout, stderr)
	}
}
