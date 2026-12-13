package updates_test

import (
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/engine/core/step"
	"github.com/zadykian/ws/macos/facts"
)

// The run states' lines: each check runs as the user, each command as root through sudo.
const (
	inPath      = "env PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin "
	commerce    = "/Library/Preferences/com.apple.commerce"
	storeScript = "[ \"$(defaults read " + commerce + " AutoUpdate 2>/dev/null)\" = 0 ]"
	storeCheck  = inPath + "sh -c " + storeScript
	storeRun    = inPath + "defaults write " + commerce + " AutoUpdate -bool false"
)

// macUnits loads the role's units on a Mac of the user v.
func macUnits(t *testing.T, m *effecttest.Machine) []kind.Unit {
	text, err := os.ReadFile("units.toml.tmpl")
	if err != nil {
		t.Fatal(err)
	}
	m.Results["id -u v"] = effecttest.Result{Out: []byte("501\n")}
	m.Results["id -g v"] = effecttest.Result{Out: []byte("20\n")}
	m.Results["dscl . -read /Users/v NFSHomeDirectory"] = effecttest.Result{Out: []byte("NFSHomeDirectory: /Users/v\n")}
	units, err := kind.Load(kind.Env{M: m, Out: &effecttest.Out{}, System: kind.MacOS, User: "v",
		Data: facts.Mac{User: "v", Home: "/Users/v"}}, fstest.MapFS{"updates/units.toml.tmpl": &fstest.MapFile{Data: text}})
	if err != nil {
		t.Fatal(err)
	}
	return units
}

func exitOne() error {
	return exec.Command("sh", "-c", "exit 1").Run()
}

func TestUpdatesUnitsChangeThroughSudoWhereTheChecksFail(t *testing.T) {
	m := effecttest.NewMachine()
	m.Results[storeCheck] = effecttest.Result{Err: exitOne()}
	m.Results[storeRun] = effecttest.Result{}
	// The checks keep failing, as the fake machine changes nothing, so each unit plans and applies
	// once.
	for _, u := range macUnits(t, m) {
		p, err := u.Step.Plan(t.Context())
		if err == nil {
			err = u.Step.Apply(t.Context(), p)
		}
		if err != nil {
			t.Fatalf("%s: %v", u.Name, err)
		}
	}
	for _, want := range []string{"run " + storeCheck, "root " + storeRun} {
		if !slices.Contains(m.Calls, want) {
			t.Errorf("calls = %q, want %q", m.Calls, want)
		}
	}
}

func TestUpdatesUnitsAskNoSudoWhereTheChecksHold(t *testing.T) {
	m := effecttest.NewMachine()
	m.Results[storeCheck] = effecttest.Result{}
	if _, err := step.Run(t.Context(), kind.Steps(macUnits(t, m)), &effecttest.Out{}, false); err != nil {
		t.Fatal(err)
	}
	for _, c := range m.Calls {
		if strings.HasPrefix(c, "root ") {
			t.Errorf("calls = %q, want no sudo where the checks hold", m.Calls)
		}
	}
}

// runCheck runs script, with the fake programs of dir first on PATH, and reports whether it passes.
func runCheck(t *testing.T, dir, script string) bool {
	cmd := exec.CommandContext(t.Context(), "sh", "-c", script) //nolint:gosec // the unit's own script, run on fakes
	cmd.Env = []string{"PATH=" + dir + ":/usr/bin:/bin"}
	return cmd.Run() == nil
}

// fake writes the program name into dir, a script that prints out and exits with status.
func fake(t *testing.T, dir, name, out string, status int) {
	text := "#!/bin/sh\ncat <<'END'\n" + out + "END\nexit " + strconv.Itoa(status) + "\n"
	if err := os.WriteFile(dir+"/"+name, []byte(text), 0o700); err != nil { //nolint:gosec // a script that the test runs
		t.Fatal(err)
	}
}

// TestStoreCheckReadsTheKey runs the check where defaults prints 0 for a false boolean, 1 for a
// true one, and fails for a missing key.
func TestStoreCheckReadsTheKey(t *testing.T) {
	for _, tc := range []struct {
		name, out string
		status    int
		want      bool
	}{
		{"off", "0\n", 0, true},
		{"on", "1\n", 0, false},
		{"missing", "", 1, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			fake(t, dir, "defaults", tc.out, tc.status)
			if got := runCheck(t, dir, storeScript); got != tc.want {
				t.Errorf("check passes = %v, want %v", got, tc.want)
			}
		})
	}
}
