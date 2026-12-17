package cli

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/roles/fork/daemon"
)

// rexSetup is rex skill setup for claude, as root runs it from a cleared env.
const rexSetup = "env -i -C /root HOME=/root PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin " +
	"rex skill setup --agent claude --session-naming"

// rexDryRun answers rex's dry run with the change of the skill and of the hook.
func rexDryRun(m *effecttest.Machine, skill, hook string) {
	m.Results[rexSetup+" --dry-run --json"] = effecttest.Result{Out: []byte(`{"steps":[` +
		`{"kind":"skill","path":"/root/.claude/skills/rex","change":"` + skill + `"},` +
		`{"kind":"hook","path":"/root/.claude/settings.json","change":"` + hook + `"}]}`)}
}

func TestRexLoadedExits(t *testing.T) {
	t.Parallel()
	bind := "rex.bind(\"ctrl+cmd+n\", \"mine\")\n"
	for text, want := range map[string]int{`dofile("/etc/ws/rex.lua")` + "\n" + bind: 0, bind: 1, bind + `dofile("/etc/ws/rex.lua")` + "\n": 2} {
		p, _ := valuesProcess("")
		status, stdout, stderr := runWs(p, text, "ubuntu", "guest", "rex", "loaded")
		if status != want || stdout != "" || (want == 2) != strings.Contains(stderr, "line 2 of init.lua") {
			t.Errorf("%q: status = %d, stdout %q, stderr %q; want %d", text, status, stdout, stderr, want)
		}
	}
}

// --check names what the dry run would change and runs no setup; the command runs it.
func TestRexSkillCheckNamesTheChangeAndTheCommandRunsIt(t *testing.T) {
	t.Parallel()
	p, m := valuesProcess("---\n")
	rexDryRun(m, "unchanged", "updated")
	status, stdout, stderr := runWs(p, "", "ubuntu", "guest", "rex", "skill", "--check")
	if status != 1 || stdout != "" || !strings.Contains(stderr, "to do: run rex skill setup for claude: hook updated") {
		t.Errorf("--check: status = %d, stdout %q, stderr %q", status, stdout, stderr)
	}
	for _, c := range m.Calls {
		if strings.HasSuffix(c, rexSetup) {
			t.Errorf("--check ran %q", c)
		}
	}
	m.Results[rexSetup] = effecttest.Result{}
	if status, _, stderr := runWs(p, "", "ubuntu", "guest", "rex", "skill"); status != 0 || !strings.Contains(stderr, "hook updated") {
		t.Errorf("skill: status = %d, stderr %q", status, stderr)
	}
	rexDryRun(m, "unchanged", "unchanged")
	if status, stdout, stderr := runWs(p, "", "ubuntu", "guest", "rex", "skill", "--check"); status != 0 || stdout != "" || stderr != "" {
		t.Errorf("--check when done: status = %d, stdout %q, stderr %q", status, stdout, stderr)
	}
}

// rexCommand is a command of rex as root runs it from a cleared env.
const rexCommand = "env -i -C /root HOME=/root PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin rex "

// --check names the reload and runs no rex; the command reloads a running server and stamps, after
// which --check holds.
func TestRexConfigCheckNamesTheReloadAndTheCommandRunsIt(t *testing.T) {
	t.Parallel()
	p, m := valuesProcess("---\n")
	m.Files["/etc/ws/rex.lua"] = []byte("-- module\n")
	m.Results[rexCommand+"server status"] = effecttest.Result{}
	m.Results[rexCommand+"config reload"] = effecttest.Result{}
	status, stdout, stderr := runWs(p, "", "ubuntu", "guest", "rex", "config", "--check")
	if status != 1 || stdout != "" || !strings.Contains(stderr, "to do: reload root's Rex config") {
		t.Errorf("--check: status = %d, stdout %q, stderr %q", status, stdout, stderr)
	}
	for _, c := range m.Calls {
		if strings.HasSuffix(c, "rex config reload") {
			t.Errorf("--check ran %q", c)
		}
	}
	if status, _, stderr := runWs(p, "", "ubuntu", "guest", "rex", "config"); status != 0 {
		t.Fatalf("config: status = %d, stderr %q", status, stderr)
	}
	if status, stdout, stderr := runWs(p, "", "ubuntu", "guest", "rex", "config", "--check"); status != 0 || stdout != "" || stderr != "" {
		t.Errorf("--check when done: status = %d, stdout %q, stderr %q", status, stdout, stderr)
	}
}

// Rex's module types commands of ws, so a rename of one fails here and not in a guest's session.
func TestRexModuleNamesGuestCommands(t *testing.T) {
	t.Parallel()
	text, err := os.ReadFile(filepath.Join("..", "roles", "rex", "files", "ws.lua"))
	if err != nil {
		t.Fatal(err)
	}
	found := regexp.MustCompile(`ws (ubuntu guest [a-z]+(?: [a-z]+)*)`).FindAllStringSubmatch(string(text), -1)
	if len(found) == 0 {
		t.Fatal("the module names no command of ws")
	}
	p, _ := valuesProcess("---\n")
	root := enginecli.Root(p, Command(p))
	for _, f := range found {
		words := strings.Fields(f[1])
		if c, rest, err := root.Find(words); err != nil || len(rest) != 0 || c.CommandPath() != "ws "+f[1] {
			t.Errorf("%q finds %q with %q left: %v", f[1], c.CommandPath(), rest, err)
		}
	}
}

// The module's pattern for a forked pane's label takes each name that the fork service takes.
// So a fork that the service made is one that the re-entry finds.
func TestModuleLabelPatternTakesForkNames(t *testing.T) {
	t.Parallel()
	text, err := os.ReadFile(filepath.Join("..", "roles", "rex", "files", "ws.lua"))
	if err != nil {
		t.Fatal(err)
	}
	found := regexp.MustCompile(`match\("\^fork:\((.+)\)\$"\)`).FindStringSubmatch(string(text))
	if found == nil {
		t.Fatal("the module matches no label")
	}
	pattern := regexp.MustCompile("^(?:" + strings.ReplaceAll(found[1], "%", `\`) + ")$")
	for _, name := range []string{"a", "s261206143015", "a-b", "a1-2b", "z" + strings.Repeat("0", 62), "ci-3"} {
		if !daemon.ValidName(name) {
			t.Fatalf("test name %q is not a fork name", name)
		}
		if !pattern.MatchString(name) {
			t.Errorf("the module's pattern %q takes no %q", found[1], name)
		}
	}
}
