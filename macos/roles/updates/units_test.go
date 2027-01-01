package updates_test

import (
	"io/fs"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/pelletier/go-toml/v2"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

const (
	software = "/Library/Preferences/com.apple.SoftwareUpdate"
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

// specRun returns the check and the command of the run state name, as units.toml.tmpl gives them.
func specRun(t *testing.T, name string) (check, command []string) {
	text, err := os.ReadFile("units.toml.tmpl")
	if err != nil {
		t.Fatal(err)
	}
	var spec struct {
		State map[string]struct {
			Run struct{ Check, Command []string }
		}
	}
	if err := toml.Unmarshal(text, &spec); err != nil {
		t.Fatal(err)
	}
	run := spec.State[name].Run
	if len(run.Check) == 0 || len(run.Command) == 0 {
		t.Fatalf("units.toml.tmpl holds no check or no command of state/%s", name)
	}
	return run.Check, run.Command
}

// runs runs argv, with the fake programs of dir first on PATH, and reports whether it exits 0.
func runs(t *testing.T, dir string, argv []string) bool {
	cmd := exec.CommandContext(t.Context(), argv[0], argv[1:]...) //nolint:gosec // the unit's own command, run on fakes
	cmd.Env = []string{"PATH=" + dir + ":/usr/bin:/bin"}
	return cmd.Run() == nil
}

// fake writes the program name into dir, a script that prints out and exits with status.
func fake(t *testing.T, dir, name, out string, status int) {
	text := "#!/bin/sh\ncat <<'END'\n" + out + "END\nexit " + strconv.Itoa(status) + "\n"
	effecttest.WriteProgram(t, dir+"/"+name, text)
}

// TestStoreCheckReadsTheKey runs the check where defaults prints 0 for a false boolean, 1 for a
// true one, and fails for a missing key.
func TestStoreCheckReadsTheKey(t *testing.T) {
	t.Parallel()
	check, _ := specRun(t, "updates-store")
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
			if got := runs(t, dir, check); got != tc.want {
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
	effecttest.WriteProgram(t, dir+"/defaults", text)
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
	t.Parallel()
	check, _ := specRun(t, "updates-software")
	held := heldKeys()
	dir := t.TempDir()
	fakeDefaults(t, dir, held)
	fake(t, dir, "softwareupdate", scheduleOn, 0)
	if !runs(t, dir, check) {
		t.Error("check fails where every key holds")
	}
	for i, k := range softwareKeys {
		for _, value := range []string{k.other, ""} {
			values := slices.Clone(held)
			values[i] = k.key + "=" + value
			dir := t.TempDir()
			fakeDefaults(t, dir, values)
			fake(t, dir, "softwareupdate", scheduleOn, 0)
			if runs(t, dir, check) {
				t.Errorf("check passes where %s reads %q", k.key, value)
			}
		}
	}
}

// TestSoftwareCheckReadsTheSchedule runs the check where every key holds, as softwareupdate reads
// its schedule in each wording, and where the read fails. softwareupdated deletes the plist's
// AutomaticCheckEnabled after --schedule on, so the schedule's read alone shows it.
func TestSoftwareCheckReadsTheSchedule(t *testing.T) {
	t.Parallel()
	check, _ := specRun(t, "updates-software")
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
			if got := runs(t, dir, check); got != tc.want {
				t.Errorf("check passes = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestSoftwareCommandWritesEachKey runs the command, and reads the schedule's switch first, then
// each key's write as a boolean.
func TestSoftwareCommandWritesEachKey(t *testing.T) {
	t.Parallel()
	_, command := specRun(t, "updates-software")
	dir := t.TempDir()
	fakeDefaults(t, dir, nil)
	text := "#!/bin/sh\necho \"softwareupdate $*\" >>" + dir + "/writes\n"
	effecttest.WriteProgram(t, dir+"/softwareupdate", text)
	if !runs(t, dir, command) {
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
