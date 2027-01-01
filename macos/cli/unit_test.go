package cli

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/cli/clitest"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// runOfTheUser is a spec whose run state is the Mac's user's, with a check that passes.
const runOfTheUser = "[state.mine.run]\nuser = \"{{ .User }}\"\ncommand = [\"true\"]\ncheck = [\"test\", \"-d\", \"{{ .Home }}\"]\n"

// macUnitEnv returns the user v's Env, whose WS_ROLES holds the spec, and its machine, with no
// server and a file key.
func macUnitEnv(t *testing.T, spec string) (enginecli.Env, *effecttest.Machine) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "r"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "r", "units.toml.tmpl"), []byte(spec), 0o600); err != nil {
		t.Fatal(err)
	}
	m := effecttest.NewMachine()
	p := withEnv(fakeProcess(), map[string]string{"WS_ROLES": dir, "USER": "v", "HOME": "/Users/v"})
	// ws runs in the specs' parent, as the plugin's hooks do in mise's run directory.
	p.Machine, p.Pwd = m, filepath.Dir(dir)
	return p, m
}

func runUnit(p enginecli.Env, args ...string) (status int, stdout, stderr string) {
	return clitest.Run(p, []*cobra.Command{UnitCmd(p)}, "", append([]string{"unit"}, args...)...)
}

func TestMacUnitSide(t *testing.T) {
	t.Parallel()
	s := unitSide(fakeProcess())
	if s.Dir != "/opt/ws/macos/roles" || s.Root || s.Units != nil || s.System.String() != "macOS" {
		t.Errorf("side = %+v, want the Mac's specs, no root, no systemd", s)
	}
	p, _ := macUnitEnv(t, runOfTheUser)
	if status, stdout, stderr := runUnit(p, "list"); status != 0 || stdout != "state/mine\n" {
		t.Errorf("list: status = %d, stdout = %q, stderr = %q; want the spec of WS_ROLES", status, stdout, stderr)
	}
}

func TestMacUnitReadsAsTheUser(t *testing.T) {
	t.Parallel()
	p, m := macUnitEnv(t, runOfTheUser)
	m.Results["env PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin test -d /Users/v"] = effecttest.Result{}
	if status, stdout, stderr := runUnit(p, "read", "state/mine"); status != 0 || stdout != "state/mine\tin-sync\n" {
		t.Errorf("read: status = %d, stdout = %q, stderr = %q", status, stdout, stderr)
	}
	for _, c := range m.Calls {
		if strings.HasPrefix(c, "root ") {
			t.Errorf("read called %q, want no sudo", c)
		}
	}
	if !slices.ContainsFunc(m.Calls, func(c string) bool { return strings.HasSuffix(c, "test -d /Users/v") }) {
		t.Errorf("calls = %q, want the check", m.Calls)
	}
}

func TestMacUnitRefusesRoot(t *testing.T) {
	t.Parallel()
	p, _ := macUnitEnv(t, runOfTheUser)
	p.Euid = 0
	if status, _, stderr := runUnit(p, "list"); status != 1 || !strings.Contains(stderr, "not root") {
		t.Errorf("list as root: status = %d, stderr = %q; want the refusal", status, stderr)
	}
}

func TestMacUnitRunsTheUsersCommandBare(t *testing.T) {
	t.Parallel()
	p, m := macUnitEnv(t, strings.Replace(runOfTheUser, "-d", "-f", 1))
	m.Results["env PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin true"] = effecttest.Result{}
	status, _, stderr := runUnit(p, "write", "state/mine")
	if !slices.Contains(m.Calls, "run env PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin true") {
		t.Errorf("write: status = %d, stderr = %q, calls %q; want the command run as v with no sudo", status, stderr, m.Calls)
	}
}

// TestMacReadUnitsNamesEachThatIsDue reads as the plugin's hook does, for the config's one line. A run
// from /opt/ws loads that line and no role, so there the read fails with every unit in sync too.
func TestMacReadUnitsNamesEachThatIsDue(t *testing.T) {
	t.Parallel()
	spec := strings.ReplaceAll(runOfTheUser, "mine", "a") +
		"[state.b.run]\nuser = \"{{ .User }}\"\ncommand = [\"true\"]\ncheck = [\"test\", \"-e\", \"/b\"]\n"
	p, m := macUnitEnv(t, spec)
	asUser := "env PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin "
	m.Results[asUser+"test -d /Users/v"] = effecttest.Result{}
	m.Results[asUser+"test -e /b"] = effecttest.Result{Err: errors.New("exit status 1")}
	status, stdout, stderr := runUnit(p, "read", "units")
	if status != 0 || !strings.HasPrefix(stdout, "units\t1 due: state/b ") || strings.Count(stdout, "\n") != 1 {
		t.Errorf("with b's change: status = %d, stdout = %q, stderr = %q; want b alone due", status, stdout, stderr)
	}
	m.Results[asUser+"test -e /b"] = effecttest.Result{}
	if status, stdout, stderr := runUnit(p, "read", "units"); status != 0 || stdout != "units\tin-sync\n" {
		t.Errorf("with b in sync: status = %d, stdout = %q, stderr = %q", status, stdout, stderr)
	}
	runDir := p.Pwd
	p.Pwd = filepath.Dir(runDir)
	want := "units\tfails: mise runs in " + p.Pwd + ", which loads none of the roles: run mise in " + runDir + "\n"
	if status, stdout, stderr := runUnit(p, "read", "units"); status != 0 || stdout != want {
		t.Errorf("from the root: status = %d, stdout = %q, stderr = %q; want %q", status, stdout, stderr, want)
	}
}
