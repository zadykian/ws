package cli

import (
	"strings"
	"testing"

	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/cli/clitest"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/resource/account"
	"github.com/zadykian/ws/internal/claudecfg/claudecfgtest"
)

// claudeProcess is a process as root on the values given. Its units are a fake, as the claude
// commands plan them there and never over D-Bus.
func claudeProcess(values string) (*effecttest.Machine, func(args ...string) (int, string, string)) {
	p, m := valuesProcess(values)
	u := &effecttest.Units{}
	return m, func(args ...string) (int, string, string) {
		root := enginecli.Group("ubuntu", "Ubuntu", enginecli.Group("guest", "the guest", newClaudeCmd(p, u)))
		return clitest.Run(p, []*cobra.Command{root}, "", append([]string{"ubuntu", "guest", "claude"}, args...)...)
	}
}

// settings writes root's file through root's account. claudecfg's tests hold what it writes.
func TestClaudeSettingsWritesRootsFile(t *testing.T) {
	t.Parallel()
	m, ws := claudeProcess("---\n")
	claudecfgtest.ExpectWrite(m, "env -i -C /root HOME=/root "+account.SystemPath, "/root/.claude/settings.json")
	if status, _, stderr := ws("settings"); status != 0 || len(m.Inputs) != 1 {
		t.Errorf("settings: status = %d, stderr %q, inputs %d", status, stderr, len(m.Inputs))
	}
}

func TestClaudeCommandsReadTheValues(t *testing.T) {
	t.Parallel()
	p, _ := valuesProcess("---\nWS_NO_SUCH_KEY: 1\n")
	for _, name := range []string{"settings", "telemetry"} {
		if status, _, stderr := runWs(p, "", "ubuntu", "guest", "claude", name, "--check"); status != 1 ||
			!strings.Contains(stderr, "WS_NO_SUCH_KEY") {
			t.Errorf("%s: status = %d, stderr %q", name, status, stderr)
		}
	}
}
