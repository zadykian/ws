package cli

import (
	"strconv"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/cli/clitest"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/resource/account"
	"github.com/zadykian/ws/internal/claudecfg"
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

// settings holds both of claude's caps on agents at the guest's cores: its check names one that
// differs, with ws's value, and is quiet after a run.
func TestClaudeSettingsHoldTheCapsAtTheCores(t *testing.T) {
	const file = "/root/.claude/settings.json"
	m, ws := claudeProcess("---\n")
	claudecfgtest.ExpectWrite(m, "env -i -C /root HOME=/root "+account.SystemPath, file)
	if status, _, stderr := ws("settings"); status != 0 || len(m.Inputs) != 1 {
		t.Fatalf("settings: status = %d, stderr %q, inputs %d", status, stderr, len(m.Inputs))
	}
	cores := strconv.Itoa(claudecfg.Cores())
	key := `"CLAUDE_CODE_MAX_CONCURRENT_SUBAGENTS": `
	m.Files[file] = []byte(strings.Replace(m.Inputs[0], key+`"`+cores+`"`, key+`"`+cores+`0"`, 1))
	if status, _, stderr := ws("settings", "--check"); status != 1 ||
		!strings.Contains(stderr, "set in "+file+": env.CLAUDE_CODE_MAX_CONCURRENT_SUBAGENTS="+cores) {
		t.Fatalf("--check: status = %d, stderr %q; want 1, the cap named", status, stderr)
	}
	if status, _, stderr := ws("settings"); status != 0 || len(m.Inputs) != 2 {
		t.Fatalf("second settings: status = %d, stderr %q", status, stderr)
	}
	m.Files[file] = []byte(m.Inputs[1])
	if status, stdout, stderr := ws("settings", "--check"); status != 0 || stdout != "" || stderr != "" {
		t.Errorf("--check after a run: status = %d, stdout %q, stderr %q", status, stdout, stderr)
	}
}

// plugins' check lists the toolkit's plugins as root, names the one claude lacks, and installs none.
func TestClaudePluginsCheckNamesAPluginMissing(t *testing.T) {
	const claudeAsRoot = "env -i -C /root HOME=/root PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin env -u CLAUDE_CONFIG_DIR /root/.local/bin/claude plugin "
	m, ws := claudeProcess("---\n")
	m.Files["/root/.local/bin/claude"] = nil
	m.Results[claudeAsRoot+"marketplace list --json"] = effecttest.Result{Out: []byte(`[{"name":"zadykian","repo":"zadykian/toolkit"}]`)}
	var on []string
	for _, p := range []string{"design", "docs", "flow", "lean"} {
		on = append(on, `{"id":"`+p+`@zadykian","scope":"user","enabled":true}`)
	}
	m.Results[claudeAsRoot+"list --json"] = effecttest.Result{Out: []byte("[" + strings.Join(on, ",") + "]")}
	status, _, stderr := ws("plugins", "--check")
	if status != 1 || !strings.Contains(stderr, "install and enable the plugin lint@zadykian") || strings.Contains(stderr, "marketplace zadykian") {
		t.Errorf("status = %d, stderr %q", status, stderr)
	}
	for _, c := range m.Calls {
		if strings.Contains(c, " install ") {
			t.Errorf("--check ran %q", c)
		}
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
	for _, name := range []string{"settings", "telemetry", "marketplaces", "plugins"} {
		if status, _, stderr := runWs(p, "", "ubuntu", "guest", "claude", name, "--check"); status != 1 ||
			!strings.Contains(stderr, "WS_NO_SUCH_KEY") {
			t.Errorf("%s: status = %d, stderr %q", name, status, stderr)
		}
	}
}
