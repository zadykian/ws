package cli

import (
	"strconv"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/internal/claudecfg"
)

// claude settings holds both caps on agents at the Mac's cores: its check names one that differs,
// with ws's value, and is quiet after a run.
func TestClaudeSettingsHoldTheCapsAtTheCores(t *testing.T) {
	const file = "/h/.claude/settings.json"
	m := effecttest.NewMachine()
	m.Results[`sh -c umask 022 && mkdir -p "${1%/*}" && cat >"$1" sh `+file] = effecttest.Result{}
	run := partEnv(m)
	if status, _, stderr := run("claude", "settings"); status != 0 || len(m.Inputs) != 1 {
		t.Fatalf("settings: status = %d, stderr %q", status, stderr)
	}
	cores := strconv.Itoa(claudecfg.Cores())
	key := `"CLAUDE_CODE_WORKFLOW_MAX_CONCURRENT_AGENTS": `
	m.Files[file] = []byte(strings.Replace(m.Inputs[0], key+`"`+cores+`"`, key+`"`+cores+`0"`, 1))
	if status, _, stderr := run("claude", "settings", "--check"); status != 1 ||
		!strings.Contains(stderr, "set in "+file+": env.CLAUDE_CODE_WORKFLOW_MAX_CONCURRENT_AGENTS="+cores) {
		t.Fatalf("--check: status = %d, stderr %q; want 1, the cap named", status, stderr)
	}
	if status, _, stderr := run("claude", "settings"); status != 0 || len(m.Inputs) != 2 {
		t.Fatalf("second settings: status = %d, stderr %q", status, stderr)
	}
	m.Files[file] = []byte(m.Inputs[1])
	if status, stdout, stderr := run("claude", "settings", "--check"); status != 0 || stdout != "" || stderr != "" {
		t.Errorf("--check after a run: status = %d, stdout %q, stderr %q", status, stdout, stderr)
	}
}

// claude settings writes the file under HOME as the user, and --check then passes.
func TestClaudeSettingsWritesTheUsersFile(t *testing.T) {
	m := effecttest.NewMachine()
	write := `sh -c umask 022 && mkdir -p "${1%/*}" && cat >"$1" sh /h/.claude/settings.json`
	m.Results[write] = effecttest.Result{}
	run := partEnv(m)
	if status, _, stderr := run("claude", "settings", "--check"); status != 1 ||
		!strings.Contains(stderr, "create /h/.claude/settings.json with: permissions.allow") {
		t.Fatalf("settings --check: status = %d, stderr = %q; want 1, the file due", status, stderr)
	}
	if status, _, stderr := run("claude", "settings"); status != 0 || len(m.Inputs) != 1 {
		t.Fatalf("settings: status = %d, stderr = %q, inputs %d; want 0, one write", status, stderr, len(m.Inputs))
	}
	m.Files["/h/.claude/settings.json"] = []byte(m.Inputs[0])
	if status, _, stderr := run("claude", "settings", "--check"); status != 0 {
		t.Errorf("second --check: status = %d, stderr = %q; want 0", status, stderr)
	}
}

func TestClaudeCommandsNeedHome(t *testing.T) {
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
	run := partEnv(effecttest.NewMachine())
	if status, stdout, stderr := run("claude", "plugins", "--check"); status != 0 || stdout != "" || stderr != "" {
		t.Errorf("plugins --check: status = %d, stdout %q, stderr %q; want 0 and quiet", status, stdout, stderr)
	}
}
