package devtools_test

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/pelletier/go-toml/v2"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/engine/core/step"
)

// userPath is the PATH that a run state's command of the user's runs with.
const userPath = "PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"

// serversDir is where the npm servers go for the user v.
const serversDir = "/Users/v/.local/lib/language-servers"

// stateRun returns the command and the check of the state name, as the spec gives them for the user v.
func stateRun(t *testing.T, name string) (command, check []string) {
	t.Helper()
	text, err := os.ReadFile("units.toml.tmpl")
	if err != nil {
		t.Fatal(err)
	}
	var u struct {
		State map[string]struct {
			Run struct {
				User    string   `toml:"user"`
				Command []string `toml:"command"`
				Check   []string `toml:"check"`
			} `toml:"run"`
		} `toml:"state"`
	}
	if err := toml.Unmarshal(text, &u); err != nil {
		t.Fatal(err)
	}
	r := u.State[name].Run
	if r.User != "{{ .User }}" {
		t.Fatalf("%s runs as %q, want the user's", name, r.User)
	}
	home := func(argv []string) []string {
		out := make([]string, len(argv))
		for i, a := range argv {
			out[i] = strings.ReplaceAll(a, "{{ .Home }}", "/Users/v")
		}
		return out
	}
	return home(r.Command), home(r.Check)
}

// stateLines returns the command lines that the fake machine sees for the state's run and its check,
// each run as ws's own user with the unit's PATH.
func stateLines(t *testing.T, name string) (run, check string) {
	command, checkArgv := stateRun(t, name)
	line := func(argv []string) string { return strings.Join(slices.Concat([]string{"env", userPath}, argv), " ") }
	return line(command), line(checkArgv)
}

// statesRun makes the fake machine's check of each state fail until its run, and hold after it.
func statesRun(t *testing.T, m *effecttest.Machine) {
	m.After = map[string]map[string]effecttest.Result{}
	for _, name := range []string{"devtools-npm", "gpg-agent"} {
		run, check := stateLines(t, name)
		m.Results[check] = effecttest.Result{Err: errors.New("exit status 1")}
		m.Results[run] = effecttest.Result{}
		m.After[run] = map[string]effecttest.Result{check: {}}
	}
	cp, check := pinwardLines()
	m.Results[check] = effecttest.Result{Err: errors.New("exit status 1")}
	m.Results[cp] = effecttest.Result{}
	m.After[cp] = map[string]effecttest.Result{check: {}}
}

func npmUnit(t *testing.T, units []kind.Unit) kind.Unit {
	i := slices.IndexFunc(units, func(u kind.Unit) bool { return u.Name == "state/devtools-npm" })
	if i < 0 {
		t.Fatal("no unit state/devtools-npm")
	}
	return units[i]
}

// npm ci runs under mise's Node, as the user, where the stamp's check fails, and not where it holds.
func TestNpmCiRunsUnderMisesNodeWhereTheStampFails(t *testing.T) {
	t.Parallel()
	run, check := stateLines(t, "devtools-npm")
	if !strings.HasPrefix(run, "env "+userPath+" mise -C /opt/ws/macos exec -- sh -c ") ||
		!strings.HasSuffix(run, " sh "+serversDir) {
		t.Errorf("run %q, want npm ci under mise exec in %s", run, serversDir)
	}
	m := effecttest.NewMachine()
	statesRun(t, m)
	u := npmUnit(t, macUnits(t, m))
	p, err := u.Step.Plan(t.Context())
	if err != nil || len(p.Changes) != 1 {
		t.Fatalf("plan with no stamp = %v, %v; want npm ci", p.Changes, err)
	}
	if err := u.Step.Apply(t.Context(), p); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(m.Calls, "run "+run) {
		t.Errorf("calls %q lack the user's run of %q", m.Calls, run)
	}
	m.Results[check] = effecttest.Result{}
	if p, err := u.Step.Plan(t.Context()); err != nil || len(p.Changes) > 0 {
		t.Errorf("plan with the stamp = %v, %v; want none", p.Changes, err)
	}
}

// The lines run as the shell runs them, with a fake npm and the shasum of macOS's base. The stamp
// holds both files' sums: the check fails where either changes, or node_modules goes. A failed npm
// ci leaves no stamp.
func TestNpmStampCoversBothFiles(t *testing.T) {
	t.Parallel()
	shasum, err := exec.LookPath("shasum")
	if err != nil {
		t.Fatalf("shasum, which the check runs as macOS has it: %v", err)
	}
	command, check := stateRun(t, "devtools-npm")
	i := slices.Index(command, "--")
	if i < 0 || len(command) != i+6 || len(check) != 5 {
		t.Fatalf("command %q, check %q; want shell lines with the directory last", command, check)
	}
	bin, dir := t.TempDir(), t.TempDir()
	for name, body := range map[string]string{
		"npm":    `[ "$1" = ci ] && rm -rf node_modules && mkdir node_modules && [ ! -e fail ]`,
		"shasum": `exec ` + shasum + ` "$@"`,
	} {
		effecttest.WriteProgram(t, filepath.Join(bin, name), "#!/bin/sh\n"+body+"\n")
	}
	sh := func(argv []string) bool {
		cmd := exec.Command(argv[0], argv[1], argv[2], argv[3], dir) //nolint:gosec // G204: the role's own line
		cmd.Env = []string{"PATH=" + bin + ":/usr/bin:/bin"}
		var out bytes.Buffer
		cmd.Stdout, cmd.Stderr = &out, &out
		err := cmd.Run()
		t.Log(out.String())
		return err == nil
	}
	ci := command[i+1:]
	for _, name := range []string{"package.json", "package-lock.json"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(name+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if sh(check) {
		t.Error("the check passed before npm ci")
	}
	if !sh(ci) || !sh(check) {
		t.Fatal("npm ci, or the check after it, failed")
	}
	for _, change := range []func() error{
		func() error { return os.WriteFile(filepath.Join(dir, "package.json"), []byte("bumped\n"), 0o600) },
		func() error { return os.WriteFile(filepath.Join(dir, "package-lock.json"), []byte("bumped\n"), 0o600) },
		func() error { return os.RemoveAll(filepath.Join(dir, "node_modules")) },
	} {
		if !sh(ci) {
			t.Fatal("npm ci failed")
		}
		if err := change(); err != nil {
			t.Fatal(err)
		}
		if sh(check) {
			t.Error("the check passed after a change")
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "fail"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if sh(ci) {
		t.Error("a failed npm ci passed")
	}
	if _, err := os.Stat(filepath.Join(dir, "node_modules/.ws-sha256")); err == nil {
		t.Error("a failed npm ci left a stamp")
	}
}

// Each npm server starts by `env node`, and mise's Node is on no PATH: /usr/local/bin, which
// /etc/paths names, links to the Node of [tools]. The link names its version by tool, as Go's does.
func TestNodeIsLinkedToMisesInstall(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	statesRun(t, m)
	m.Dirs["/usr/local/bin"] = 0o755
	if _, err := step.Run(t.Context(), kind.Steps(macUnits(t, m)), &effecttest.Out{}, false); err != nil {
		t.Fatal(err)
	}
	want := "/Users/v/.local/share/mise/installs/node/VERSION/bin/node"
	if got := m.Links["/usr/local/bin/node"]; got != want {
		t.Errorf("/usr/local/bin/node -> %q, want %q", got, want)
	}
}
