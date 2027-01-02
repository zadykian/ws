package claude_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/ubuntu/roles/rolestest"
	"github.com/zadykian/ws/ubuntu/values"
)

// guest loads claude's spec, and devtools', whose rustup claude's units follow, on a guest with
// root's home and its own values in yml. The units print to the Out that it returns.
func guest(t *testing.T, yml string) (*effecttest.Machine, []kind.Unit, *effecttest.Out) {
	v, err := values.Parse([]byte(yml))
	if err != nil {
		t.Fatal(err)
	}
	m, out := effecttest.NewMachine(), &effecttest.Out{}
	m.Dirs["/root"] = 0o750
	return m, rolestest.UnitsOn(t, m, kind.Env{Data: v, Side: "guest", Out: out},
		rolestest.Specs(t, "claude/units.toml.tmpl", "claude/files/ws-claude-history.service",
			"claude/files/ws-claude-history.timer", "claude/files/skill-fork.md", "claude/files/skill-review-round.md",
			"claude/files/skill-review-ask.md", "claude/files/ws-guest.md.tmpl",
			"devtools/units.toml.tmpl", "devtools/mise.toml", "devtools/mise.guest.toml", "devtools/files/gh-hosts.yml.tmpl",
			"devtools/files/install_location", "devtools/files/npm/package.json", "devtools/files/npm/package-lock.json",
			"devtools/files/dotnet/sdks.toml")), out
}

// installScript is the script of claude's installer units, as units.toml.tmpl gives it.
func installScript(t *testing.T) string {
	text, err := os.ReadFile("units.toml.tmpl")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`"-c", '([^']*)'`).FindSubmatch(text)
	if m == nil {
		t.Fatal("units.toml.tmpl holds no installer's script")
	}
	return string(m[1])
}

// runInstaller runs the installers' script with a curl that runs curlBody, and returns what the
// shell it pipes the script into printed.
func runInstaller(t *testing.T, curlBody string) (string, error) {
	dir := t.TempDir()
	effecttest.WriteProgram(t, filepath.Join(dir, "curl"), "#!/bin/sh\n"+curlBody+"\n")
	cmd := exec.Command("sh", "-c", installScript(t), "sh", "https://example.test/install.sh", "WS_TEST=given", "sh") //nolint:gosec // G204: the role's own script
	cmd.Env = []string{"PATH=" + dir + ":/usr/bin:/bin"}
	out, err := cmd.Output()
	return string(out), err
}

func TestClaudeInstallerRunsTheFetchedScriptWithItsEnv(t *testing.T) {
	t.Parallel()
	out, err := runInstaller(t, `echo 'echo "ran with $WS_TEST"'`)
	if err != nil || out != "ran with given\n" {
		t.Errorf("out %q, %v; want the script run with the env", out, err)
	}
}

func TestClaudeInstallerRunsNothingWhereCurlFails(t *testing.T) {
	t.Parallel()
	out, err := runInstaller(t, `echo 'echo partial'; exit 22`)
	if err == nil || out != "" {
		t.Errorf("out %q, %v; want a failure and no part of the script run", out, err)
	}
}
