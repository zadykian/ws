package updates_test

import (
	"io/fs"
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
	software    = "/Library/Preferences/com.apple.SoftwareUpdate"
	// scheduleOn is softwareupdate's read of its schedule on GitHub's macOS image, the schedule on.
	scheduleOn = "Automatic checking for updates is turned on\n"
)

// softwareKeys are the keys of macOS's own updates, each with the boolean that the command writes
// and the value that defaults reads back, with the other value.
var softwareKeys = []struct{ key, write, value, other string }{
	{"AutomaticDownload", "true", "1", "0"},
	{"CriticalUpdateInstall", "true", "1", "0"},
	{"ConfigDataInstall", "true", "1", "0"},
	{"AutomaticallyInstallMacOSUpdates", "false", "0", "1"},
}

// softwareScripts returns the check's script and the command's, as the unit writes them.
func softwareScripts() (check, run string) {
	var reads, writes []string
	for _, k := range softwareKeys {
		reads = append(reads, `[ "$(defaults read "$1" `+k.key+` 2>/dev/null)" = `+k.value+` ]`)
		writes = append(writes, `defaults write "$1" `+k.key+` -bool `+k.write)
	}
	return "softwareupdate --schedule 2>/dev/null | grep -q ' on$' && " + strings.Join(reads, " && "),
		"softwareupdate --schedule on && " + strings.Join(writes, " && ")
}

// softwareLines returns the check's line and the command's, as the fake machine records them.
func softwareLines() (check, run string) {
	c, r := softwareScripts()
	return inPath + "sh -c " + c + " sh " + software, inPath + "sh -c " + r + " sh " + software
}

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
	softwareCheck, softwareRun := softwareLines()
	m.Results[storeCheck], m.Results[softwareCheck] = effecttest.Result{Err: exitOne()}, effecttest.Result{Err: exitOne()}
	m.Results[storeRun], m.Results[softwareRun] = effecttest.Result{}, effecttest.Result{}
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
	for _, want := range []string{"run " + storeCheck, "root " + storeRun, "run " + softwareCheck, "root " + softwareRun} {
		if !slices.Contains(m.Calls, want) {
			t.Errorf("calls = %q, want %q", m.Calls, want)
		}
	}
}

func TestUpdatesUnitsAskNoSudoWhereTheChecksHold(t *testing.T) {
	m := effecttest.NewMachine()
	softwareCheck, _ := softwareLines()
	m.Results[storeCheck], m.Results[softwareCheck] = effecttest.Result{}, effecttest.Result{}
	if _, err := step.Run(t.Context(), kind.Steps(macUnits(t, m)), &effecttest.Out{}, false); err != nil {
		t.Fatal(err)
	}
	for _, c := range m.Calls {
		if strings.HasPrefix(c, "root ") {
			t.Errorf("calls = %q, want no sudo where the checks hold", m.Calls)
		}
	}
}

// runCheck runs script with args, with the fake programs of dir first on PATH, and reports whether
// it passes.
func runCheck(t *testing.T, dir, script string, args ...string) bool {
	cmd := exec.CommandContext(t.Context(), "sh", append([]string{"-c", script}, args...)...) //nolint:gosec // the unit's own script, run on fakes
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

// fakeDefaults writes a defaults into dir. It reads a key's value from the lines KEY=VALUE of
// values, and fails on a missing key. It logs each write's arguments to dir/writes.
func fakeDefaults(t *testing.T, dir string, values []string) {
	if err := os.WriteFile(dir+"/values", []byte(strings.Join(values, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	text := "#!/bin/sh\n[ \"$1\" = write ] && { echo \"$*\" >>" + dir + "/writes; exit 0; }\n" +
		"[ \"$2\" = " + software + " ] || exit 1\ngrep \"^$3=\" " + dir + "/values | cut -d= -f2 | grep .\n"
	if err := os.WriteFile(dir+"/defaults", []byte(text), 0o700); err != nil { //nolint:gosec // a script that the test runs
		t.Fatal(err)
	}
}

// heldKeys returns each key as the command leaves it, KEY=VALUE, as fakeDefaults reads values.
func heldKeys() []string {
	held := make([]string, len(softwareKeys))
	for i, k := range softwareKeys {
		held[i] = k.key + "=" + k.value
	}
	return held
}

// TestSoftwareCheckReadsEachKey runs the check where the schedule is on and every key holds, and
// where each key in turn reads otherwise or is missing.
func TestSoftwareCheckReadsEachKey(t *testing.T) {
	check, _ := softwareScripts()
	held := heldKeys()
	dir := t.TempDir()
	fakeDefaults(t, dir, held)
	fake(t, dir, "softwareupdate", scheduleOn, 0)
	if !runCheck(t, dir, check, "sh", software) {
		t.Error("check fails where every key holds")
	}
	for i, k := range softwareKeys {
		for _, value := range []string{k.other, ""} {
			values := slices.Clone(held)
			values[i] = k.key + "=" + value
			dir := t.TempDir()
			fakeDefaults(t, dir, values)
			fake(t, dir, "softwareupdate", scheduleOn, 0)
			if runCheck(t, dir, check, "sh", software) {
				t.Errorf("check passes where %s reads %q", k.key, value)
			}
		}
	}
}

// TestSoftwareCheckReadsTheSchedule runs the check where every key holds, as softwareupdate reads
// its schedule in each wording, and where the read fails. softwareupdated deletes the plist's
// AutomaticCheckEnabled after --schedule on, so the schedule's read alone shows it.
func TestSoftwareCheckReadsTheSchedule(t *testing.T) {
	check, _ := softwareScripts()
	held := heldKeys()
	for _, tc := range []struct {
		name, out string
		status    int
		want      bool
	}{
		{"on", scheduleOn, 0, true},
		{"on in older words", "Automatic check is on\n", 0, true},
		{"off", "Automatic checking for updates is turned off\n", 0, false},
		{"refused", "", 1, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			fakeDefaults(t, dir, held)
			fake(t, dir, "softwareupdate", tc.out, tc.status)
			if got := runCheck(t, dir, check, "sh", software); got != tc.want {
				t.Errorf("check passes = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestSoftwareCommandWritesEachKey runs the command, and reads the schedule's switch first, then
// each key's write as a boolean.
func TestSoftwareCommandWritesEachKey(t *testing.T) {
	_, run := softwareScripts()
	dir := t.TempDir()
	fakeDefaults(t, dir, nil)
	text := "#!/bin/sh\necho \"softwareupdate $*\" >>" + dir + "/writes\n"
	if err := os.WriteFile(dir+"/softwareupdate", []byte(text), 0o700); err != nil { //nolint:gosec // a script that the test runs
		t.Fatal(err)
	}
	if !runCheck(t, dir, run, "sh", software) {
		t.Fatal("the command fails")
	}
	writes, err := fs.ReadFile(os.DirFS(dir), "writes")
	if err != nil {
		t.Fatal(err)
	}
	want := "softwareupdate --schedule on\n"
	for _, k := range softwareKeys {
		want += "write " + software + " " + k.key + " -bool " + k.write + "\n"
	}
	if string(writes) != want {
		t.Errorf("writes = %q, want %q", writes, want)
	}
}
