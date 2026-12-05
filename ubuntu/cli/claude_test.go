package cli

import (
	"strings"
	"testing"

	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/cli/clitest"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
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

func TestClaudeCheckExitsOneWhereAChangeIsDue(t *testing.T) {
	m, ws := claudeProcess("---\nWS_CLAUDE_MARKETPLACES:\n  - name: acme\n    source: acme/plugins\n")
	status, stdout, stderr := ws("marketplaces", "--check")
	if status != 1 || stdout != "" || !strings.Contains(stderr, "add the plugin marketplace acme from acme/plugins") {
		t.Errorf("status = %d, stdout %q, stderr %q", status, stdout, stderr)
	}
	for _, c := range m.Calls {
		if strings.Contains(c, "marketplace add") {
			t.Errorf("--check ran %q", c)
		}
	}
}

func TestClaudeCheckExitsZeroWhenDone(t *testing.T) {
	m, ws := claudeProcess("---\nWS_CLAUDE_MARKETPLACES:\n  - name: acme\n    source: acme/plugins\n")
	m.Files["/root/.local/bin/claude"] = nil
	m.Results["env -i -C /root HOME=/root PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin env -u CLAUDE_CONFIG_DIR /root/.local/bin/claude plugin marketplace list --json"] = effecttest.Result{Out: []byte(`[{"name":"acme","repo":"acme/plugins"}]`)}
	if status, stdout, stderr := ws("marketplaces", "--check"); status != 0 || stdout != "" || stderr != "" {
		t.Errorf("status = %d, stdout %q, stderr %q", status, stdout, stderr)
	}
}

func TestClaudeMarketplacesOfAnEmptyListAskClaudeNothing(t *testing.T) {
	m, ws := claudeProcess("---\n")
	m.Files["/root/.local/bin/claude"] = nil
	if status, _, stderr := ws("marketplaces"); status != 0 || stderr != "" {
		t.Errorf("status = %d, stderr %q", status, stderr)
	}
	for _, c := range m.Calls {
		if strings.Contains(c, "marketplace") {
			t.Errorf("an empty list ran %q", c)
		}
	}
}

func TestClaudeCommandsReadTheValues(t *testing.T) {
	p, _ := valuesProcess("---\nWS_NO_SUCH_KEY: 1\n")
	for _, name := range []string{"settings", "telemetry", "marketplaces"} {
		if status, _, stderr := runWs(p, "", "ubuntu", "guest", "claude", name, "--check"); status != 1 ||
			!strings.Contains(stderr, "WS_NO_SUCH_KEY") {
			t.Errorf("%s: status = %d, stderr %q", name, status, stderr)
		}
	}
}
