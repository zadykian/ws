package cli

import (
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pelletier/go-toml/v2"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/fault"
	"github.com/zadykian/ws/ubuntu/roles/base"
	"github.com/zadykian/ws/ubuntu/roles/docker"
)

// doctorCheck is a check of a role's mise.host.toml.
type doctorCheck struct {
	Run  string `toml:"run"`
	Hint string `toml:"hint"`
}

// doctorChecks are the checks of the doctor by their names, as the host's roles declare them.
func doctorChecks(t *testing.T) map[string]doctorCheck {
	t.Helper()
	files, err := filepath.Glob(rolesDir + "/*/mise.host.toml")
	if err != nil {
		t.Fatal(err)
	}
	checks := map[string]doctorCheck{}
	for _, file := range files {
		text, err := os.ReadFile(file) //nolint:gosec // G304: a role's own file
		if err != nil {
			t.Fatal(err)
		}
		// Each file adds its tables to the map.
		c := struct {
			Doctor struct {
				Checks map[string]doctorCheck `toml:"checks"`
			} `toml:"doctor"`
		}{}
		if err := toml.Unmarshal(text, &c); err != nil {
			t.Fatalf("%s: %v", file, err)
		}
		for name, check := range c.Doctor.Checks {
			checks[name] = check
		}
	}
	return checks
}

// subjectChecks are the checks whose fail names what failed. The name of each other check says it.
var subjectChecks = []string{"disks-smart", "disks-snapshots", "disks-space", "guests", "reboot", "tailnet", "units"}

// The line of each check that covers several parts writes their subjects to the file of the check's
// own name, which the notifier reads. Another name would fail nothing, and lose the subjects.
func TestAChecksLineWritesItsSubjects(t *testing.T) {
	t.Parallel()
	const old = `{"upgrade":{"nights":3,"last":"2026-12-20T06:15:00Z","why":"main: make, pid 9"}}`
	smart := effecttest.NewMachine()
	smart.Results[smartShow] = effecttest.Result{Out: []byte("ConditionResult=yes\nConditionTimestampMonotonic=7\n")}
	smart.Results["smartctl --scan -j"] = effecttest.Result{Out: []byte(`{"devices":[{"name":"/dev/sda","type":"sat"}]}`)}
	smart.Results["smartctl -H -j -n standby -d sat /dev/sda"] = effecttest.Result{Out: []byte(`{"smart_status":{"passed":false}}`)}
	snapshots := effecttest.NewMachine()
	snapshots.Files[hostVars] = []byte(guestsFile)
	snapshots.Results["incus list name=lab --format json"] = effecttest.Result{Out: []byte(`[]`)}
	nights := effecttest.NewMachine()
	nights.Files[hostVars], nights.Files[bootIDFile] = []byte(guestsFile), []byte("one\n")
	nights.Files[base.WaitsFile], nights.Files[docker.StoppedFile] = []byte(old), []byte("aaa store left-down\n")
	nights.Starts = map[string]effecttest.Result{"incus exec lab -- sh -c ": {}}
	guests := effecttest.NewMachine()
	guests.Files[hostVars] = []byte(guestsFile)
	guests.Results["incus list --columns ns --format json"] = effecttest.Result{Out: []byte(`[{"name":"lab","status":"Running"}]`)}
	guests.Starts = map[string]effecttest.Result{"incus exec lab -- sh -c ": {Err: effecttest.ExitError(1)}}
	guests.Results["incus exec lab -- sh -c true sh"] = effecttest.Result{}
	node := loggedOutHost()
	vpnHostFiles(node, vpnOn+"WS_SLOT: 2\nWS_VPN_FLOORS: [10.20.0.0/16, 10.20.9.0/16, 198.51.100.0/24]\n"+vpnResolver)

	checks := doctorChecks(t)
	faults := map[string]struct {
		m    *effecttest.Machine
		want string
	}{
		"disks-smart":     {smart, "/dev/sda\n"},
		"disks-space":     {spaceHost("9", "40"), "/\nthe pool ws\n"},
		"disks-snapshots": {snapshots, "lab\n"},
		"guests":          {guests, "lab: no answer\nlab: wrong mise env\n"},
		"tailnet":         {node, "node\nsubnet\nVPN floor 1\nVPN floor 3\nexit node\n"},
		"reboot":          {nights, "host: upgrade\nhost: containers down\n"},
	}
	for _, name := range subjectChecks {
		if name == "units" {
			continue // TestTheLineOfUnitsWritesItsSubjects runs its line, which writes the file itself.
		}
		c := faults[name]
		args, ok := strings.CutPrefix(checks[name].Run, selfPath+" ")
		if !ok {
			t.Errorf("%s: its line %q runs no ws", name, checks[name].Run)
			continue
		}
		p := fakeProcess()
		p.Machine, p.Euid = c.m, 0
		status, stdout, stderr := runWs(p, "", strings.Fields(args)...)
		if got := string(c.m.Files[path.Join(fault.Dir, name)]); status != 1 || got != c.want {
			t.Errorf("%s: status %d, stdout %q, stderr %q, subjects %q; want 1 and %q", name, status, stdout, stderr, got, c.want)
		}
	}
}
