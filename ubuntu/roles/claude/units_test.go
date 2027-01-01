package claude_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/engine/core/step"
	"github.com/zadykian/ws/ubuntu/values"
)

const self = "/usr/local/bin/ws"

// specs is claude's spec and devtools', whose rustup claude's units follow, as kind.Load finds
// them.
func specs(t *testing.T) fstest.MapFS {
	fsys := fstest.MapFS{}
	for _, name := range []string{"claude/units.toml.tmpl", "claude/files/ws-claude-history.service",
		"claude/files/ws-claude-history.timer", "claude/files/skill-fork.md", "claude/files/skill-review-round.md",
		"claude/files/skill-review-ask.md", "claude/files/ws-guest.md.tmpl",
		"devtools/units.toml.tmpl", "devtools/mise.toml", "devtools/mise.guest.toml", "devtools/files/gh-hosts.yml.tmpl",
		"devtools/files/install_location", "devtools/files/npm/package.json", "devtools/files/npm/package-lock.json",
		"devtools/files/dotnet/sdks.toml"} {
		text, err := os.ReadFile(filepath.Join("..", name)) //nolint:gosec // a file of the roles, named above
		if err != nil {
			t.Fatal(err)
		}
		fsys[name] = &fstest.MapFile{Data: text}
	}
	return fsys
}

// machine is a guest with root's home, and its env for the values of an empty file.
func machine(t *testing.T) (*effecttest.Machine, kind.Env) {
	return guest(t, "")
}

// guest is machine for the guest's own values in yml.
func guest(t *testing.T, yml string) (*effecttest.Machine, kind.Env) {
	v, err := values.Parse([]byte(yml))
	if err != nil {
		t.Fatal(err)
	}
	m := effecttest.NewMachine()
	m.Results["getent passwd root"] = effecttest.Result{Out: []byte("root:x:0:0:root:/root:/bin/bash\n")}
	m.Dirs["/root"] = 0o750
	return m, kind.Env{M: m, U: &effecttest.Units{}, Out: &effecttest.Out{}, Data: v, Side: "guest", Self: self,
		ToolsFiles: []string{"mise.toml", "mise.guest.toml"}}
}

// units loads the specs on e, and keeps claude's.
func units(t *testing.T, e kind.Env) []kind.Unit {
	all, err := kind.Load(e, specs(t))
	if err != nil {
		t.Fatal(err)
	}
	return slices.DeleteFunc(all, func(u kind.Unit) bool {
		return !strings.HasPrefix(u.Name, "state/claude-") && !strings.HasPrefix(u.Name, "file/claude-") &&
			!strings.HasPrefix(u.Name, "service/claude-")
	})
}

func unit(t *testing.T, e kind.Env, name string) kind.Unit {
	us := units(t, e)
	i := slices.IndexFunc(us, func(u kind.Unit) bool { return u.Name == name })
	if i < 0 {
		t.Fatalf("no unit %s in %q", name, kind.Names(us))
	}
	return us[i]
}

// changes returns the headlines of the unit's plan.
func changes(t *testing.T, u kind.Unit) []string {
	p, err := u.Step.Plan(t.Context())
	if err != nil {
		t.Fatalf("plan %s: %v", u.Name, err)
	}
	var got []string
	for _, c := range p.Changes {
		got = append(got, step.Headline(c))
	}
	return got
}

func apply(t *testing.T, u kind.Unit) {
	p, err := u.Step.Plan(t.Context())
	if err != nil {
		t.Fatalf("plan %s: %v", u.Name, err)
	}
	if err := u.Step.Apply(t.Context(), p); err != nil {
		t.Fatalf("apply %s: %v", u.Name, err)
	}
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
