package cli

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/roles/incus"
	"github.com/zadykian/ws/ubuntu/values"
)

const guestsFile = "WS_SLOT: 9\nWS_INCUS_GUESTS:\n  - {name: lab, address: 10.99.9.10, cpu: 4, memory: 8GiB, disk: 200GiB, docker: 100GiB}\n"

// labPub is the .pub of lab's key on the host.
const labPub = "/var/lib/ws/keys/guests/lab/sign.pub"

// pushed lets lab take the host's file from at to, as root's with mode: the push beside to, then
// the move over it.
func pushed(m *effecttest.Machine, mode, from, to string) {
	m.Results["incus file push --create-dirs --uid 0 --gid 0 --mode "+mode+" "+from+" lab"+to+".ws-new"] = effecttest.Result{}
	m.Results["incus exec lab -- mv -f -- "+to+".ws-new "+to] = effecttest.Result{}
}

// pushedAll lets lab take ws, mise, the .pub of its key and the file of the registry mirrors, and
// its values, which the push writes through incus exec.
func pushedAll(m *effecttest.Machine) {
	pushed(m, "0755", "/usr/local/bin/ws", "/usr/local/bin/ws")
	pushed(m, "0755", "/usr/local/bin/mise", "/usr/local/bin/mise")
	pushed(m, "0644", labPub, "/root/.ssh/ws-sign.pub")
	pushed(m, "0644", values.MirrorsFile, values.MirrorsFile)
	m.Starts["incus exec lab -- sh -c set -e\n"] = effecttest.Result{}
}

// runGuests runs ws ubuntu host guests of a release's ws with stdin, and returns the standard
// output and the error.
func runGuests(m *effecttest.Machine, stdin string, args ...string) (string, error) {
	c := newGuestsCmd(enginecli.Env{Machine: m, Version: "v1.2.3"}, &effecttest.Units{}, &fakeForks{}, noForks)
	var out bytes.Buffer
	c.SetArgs(args)
	c.SetIn(strings.NewReader(stdin))
	c.SetOut(&out)
	c.SetErr(&bytes.Buffer{})
	err := c.Execute()
	return out.String(), err
}

// A build that names no release pushes the host's tree too, by the guests unit's rule. Here the
// host's tree is no checkout, so the setup stops there.
func TestGuestsSetupOfABuildTakesTheHostsTree(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Files[hostVars] = []byte(guestsFile)
	m.Files["/usr/local/bin/ws"] = []byte("binary")
	m.Files["/usr/local/bin/mise"] = []byte("mise")
	m.Files[labPub] = []byte("ssh-ed25519 AAAA lab\n")
	m.Files[values.MirrorsFile] = []byte("# the mirrors\n")
	m.Results["incus list --format json"] = effecttest.Result{Out: []byte(`[{"name":"lab","status":"Stopped","profiles":["ws"]}]`)}
	pushedAll(m)
	c := newGuestsCmd(enginecli.Env{Machine: m, Version: "devel"}, &effecttest.Units{}, &fakeForks{}, noForks)
	c.SetArgs([]string{"setup", "lab"})
	c.SetOut(&bytes.Buffer{})
	c.SetErr(&bytes.Buffer{})
	if err := c.Execute(); err == nil || !strings.Contains(err.Error(), "the host holds no tree in /opt/ws") {
		t.Errorf("err = %v, want the host's tree read", err)
	}
}

func TestGuestsListShowsTheListThenTheStrays(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Files[hostVars] = []byte(guestsFile + "  - {name: build, address: 10.99.9.11, cpu: 2, memory: 4GiB, disk: 100GiB, docker: 100GiB}\n")
	m.Results["incus list --format json"] = effecttest.Result{Out: []byte(
		`[{"name":"lab","status":"Running","profiles":["ws"]},{"name":"old","status":"Stopped","profiles":["ws"]}]`)}
	out, err := runGuests(m, "", "list")
	want := "lab\t10.99.9.10\tRunning\nbuild\t10.99.9.11\tmissing\nold\t-\tStopped\tnot in WS_INCUS_GUESTS\n"
	if err != nil || out != want {
		t.Errorf("list = %q, %v, want %q", out, err, want)
	}
}

func TestGuestsSetupRunsTheGuestsSetupWhateverItsPlanSays(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	const spareKey = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIAABAgMEBQYHCAkKCwwNDg8QERITFBUWFxgZGhscHR4f"
	m.Files[hostVars] = []byte(guestsFile + "WS_KEYS: [{name: spare, key: " + spareKey + "}]\n")
	m.Files["/usr/local/bin/ws"] = []byte("binary")
	m.Files["/usr/local/bin/mise"] = []byte("mise")
	// lab runs and is in sync: it holds the host's ws and mise, its values, which are the
	// host's keys alone, and its own plan finds no change. So only a forced setup runs its setup.
	m.Results["incus list --format json"] = effecttest.Result{Out: []byte(`[{"name":"lab","status":"Running","profiles":["ws"]}]`)}
	m.Results[`incus exec lab -- sh -c test -e "$1" || exit 3; sha256sum -- "$1" sh /usr/local/bin/ws`] = effecttest.Result{
		Out: fmt.Appendf(nil, "%x  /usr/local/bin/ws\n", sha256.Sum256([]byte("binary"))),
	}
	m.Results[`incus exec lab -- sh -c test -e "$1" || exit 3; sha256sum -- "$1" sh /usr/local/bin/mise`] = effecttest.Result{
		Out: fmt.Appendf(nil, "%x  /usr/local/bin/mise\n", sha256.Sum256([]byte("mise"))),
	}
	m.Results[`incus exec lab -- sh -c test -e "$1" || exit 3; sha256sum -- "$1" sh /etc/ws/values.yml`] = effecttest.Result{
		Out: fmt.Appendf(nil, "%x  /etc/ws/values.yml\n", sha256.Sum256([]byte("WS_KEYS:\n    - name: spare\n      key: "+spareKey+"\nWS_NIGHTLY_UPGRADES_ENABLED: true\n"))),
	}
	m.Files[labPub] = []byte("ssh-ed25519 AAAA lab\n")
	m.Files[values.MirrorsFile] = []byte("# the mirrors\n")
	m.Results[`incus exec lab -- sh -c test -e "$1" || exit 3; sha256sum -- "$1" sh /root/.ssh/ws-sign.pub`] = effecttest.Result{
		Out: fmt.Appendf(nil, "%x  /root/.ssh/ws-sign.pub\n", sha256.Sum256(m.Files[labPub])),
	}
	m.Results[`incus exec lab -- sh -c test -e "$1" || exit 3; sha256sum -- "$1" sh `+values.MirrorsFile] = effecttest.Result{
		Out: fmt.Appendf(nil, "%x  %s\n", sha256.Sum256(m.Files[values.MirrorsFile]), values.MirrorsFile),
	}
	m.Results["incus exec lab -- sh -c systemctl is-system-running --wait >/dev/null 2>&1; cloud-init status --wait >/dev/null sh"] = effecttest.Result{}
	m.Results[`incus exec lab -- sh -c test -x "$1" || exit 3; ws=$1; shift; exec "$ws" ubuntu guest setup --plan "$@" sh /usr/local/bin/ws`] = effecttest.Result{}
	m.Results["incus exec lab -- /usr/local/bin/ws ubuntu guest setup"] = effecttest.Result{}
	if _, err := runGuests(m, "", "setup", "lab"); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(m.Calls, "run incus exec lab -- /usr/local/bin/ws ubuntu guest setup") {
		t.Errorf("calls %q lack the setup", m.Calls)
	}
	// A guest's secrets are its host's, so its setup takes no flag that runs the task.
	if _, err := runGuests(m, "", "setup", "lab", "--secrets"); err == nil || !strings.Contains(err.Error(), "unknown flag: --secrets") {
		t.Errorf("setup --secrets: %v, want an unknown flag", err)
	}
	if _, err := runGuests(m, "", "setup", "other"); err == nil || !strings.Contains(err.Error(), "names no guest other") {
		t.Errorf("a guest that the list lacks is refused: %v", err)
	}
}

func TestGuestsRemoveAsksThenDeletes(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Files[hostVars] = []byte(guestsFile)
	m.Results["incus list --format json"] = effecttest.Result{Out: []byte(`[{"name":"old","status":"Stopped","profiles":["ws"]},{"name":"x","profiles":["default"]}]`)}
	m.Results["incus delete --force old"] = effecttest.Result{}
	m.Results["incus storage volume list ws type=custom --format csv --columns n"] = effecttest.Result{}
	if _, err := runGuests(m, "no\n", "remove", "old"); err == nil || !strings.Contains(err.Error(), "not confirmed") {
		t.Errorf("a no deletes nothing: %v", err)
	}
	if _, err := runGuests(m, "", "remove", "old"); err == nil {
		t.Errorf("no answer deletes nothing")
	}
	for _, c := range m.Calls {
		if strings.Contains(c, "delete") {
			t.Fatalf("calls %q deleted before a yes", m.Calls)
		}
	}
	m.Files[incus.DirsConf] = []byte("d /run/ws/guests/lab 0710 0 900001 -\nd /run/ws/guests/old 0710 0 900002 -\n")
	m.Dirs["/run/ws/guests/old"] = 0o710
	out, err := runGuests(m, "yes\n", "remove", "old")
	if err != nil || !strings.Contains(out, "deleted the guest old") {
		t.Errorf("remove = %q, %v, want the guest deleted", out, err)
	}
	if _, ok := m.Dirs["/run/ws/guests/old"]; ok || string(m.Files[incus.DirsConf]) != "d /run/ws/guests/lab 0710 0 900001 -\n" {
		t.Errorf("remove left old's directory or its line: %q", m.Files[incus.DirsConf])
	}
}

// removeMachine holds the guest old, which the list lacks, with its volumes, sockets and directory.
func removeMachine() *effecttest.Machine {
	m := effecttest.NewMachine()
	m.Files[hostVars] = []byte(guestsFile)
	m.Results["incus list --format json"] = effecttest.Result{Out: []byte(`[{"name":"old","status":"Stopped","profiles":["ws"]}]`)}
	m.Results["incus delete --force old"] = effecttest.Result{}
	m.Results["incus storage volume list ws type=custom --format csv --columns n"] = effecttest.Result{Out: []byte("old-docker\nold-claude\nold-history\n")}
	m.Results["incus storage volume delete ws old-docker"] = effecttest.Result{}
	m.Results["incus storage volume delete ws old-claude"] = effecttest.Result{}
	m.Results["incus storage volume delete ws old-history"] = effecttest.Result{}
	m.Dirs["/run/ws/guests/old"] = 0o710
	m.Dirs[wantsDir] = 0o755
	for _, socket := range oldSockets {
		m.Links[wantsDir+"/"+socket] = "/etc/systemd/system/" + socket
	}
	return m
}

// wantsDir holds the links of the sockets that are enabled, and oldSockets are old's.
const wantsDir = "/etc/systemd/system/sockets.target.wants"

var oldSockets = []string{"ws-ssh-agent@old.socket", "ws-git-proxy@old.socket", "ws-apt-cache@old.socket"}

// removeOld runs ws ubuntu host guests remove old with the answer, and returns its standard
// output, its standard error and its error.
func removeOld(m *effecttest.Machine, answer string) (string, string, error) {
	return removeOldWith(m, &effecttest.Units{}, answer)
}

// stuckUnits are systemd's units where none stops.
type stuckUnits struct{ *effecttest.Units }

func (stuckUnits) Stop(context.Context, string) error { return errors.New("busy") }

// removeOldWith is removeOld with systemd's units u.
func removeOldWith(m *effecttest.Machine, u effect.Units, answer string) (string, string, error) {
	return removeOldForks(m, u, &fakeForks{}, answer)
}

func TestGuestsRemoveStopsTheSocketsBeforeTheirDirectory(t *testing.T) {
	t.Parallel()
	m, u := removeMachine(), &effecttest.Units{}
	out, _, err := removeOldWith(m, u, "yes\n")
	if err != nil || !strings.Contains(out, "stopped and disabled its agent's socket ws-ssh-agent@old.socket") ||
		!strings.Contains(out, "stopped and disabled its git proxy's socket ws-git-proxy@old.socket") ||
		!strings.Contains(out, "stopped and disabled its apt cache's socket ws-apt-cache@old.socket") {
		t.Fatalf("remove = %q, %v", out, err)
	}
	for _, unit := range []string{"ws-ssh-agent@old", "ws-git-proxy@old", "ws-apt-cache@old"} {
		for _, call := range []string{"stop " + unit + ".socket", "stop " + unit + ".service", "disable " + unit + ".socket"} {
			if !slices.Contains(u.Calls, call) {
				t.Errorf("calls %q lack %q", u.Calls, call)
			}
		}
	}
	// A socket that does not stop keeps its directory.
	m = removeMachine()
	_, _, err = removeOldWith(m, stuckUnits{&effecttest.Units{}}, "yes\n")
	if err == nil || slices.Contains(m.Calls, "root rm -rf -- /run/ws/guests/old") {
		t.Errorf("remove = %v, calls %q; want the directory kept and an error", err, m.Calls)
	}
}

func TestGuestsRemoveFailsWhereTheDirectoryStays(t *testing.T) {
	t.Parallel()
	m := removeMachine()
	m.Results["rm -rf -- /run/ws/guests/old"] = effecttest.Result{Err: errors.New("busy")}
	out, _, err := removeOld(m, "yes\n")
	if err == nil || !strings.Contains(err.Error(), "its directory /run/ws/guests/old: busy") ||
		!strings.Contains(err.Error(), "Run ws ubuntu host guests remove old again") || !strings.Contains(out, "deleted the guest old") {
		t.Fatalf("remove = %q, %v, want the guest deleted and the directory's failure", out, err)
	}
}

// The host's values load with one bad guest file: only the strict list refuses it, so remove still
// runs.
func TestGuestsRemoveRunsWhereAListedGuestHoldsABadFile(t *testing.T) {
	t.Parallel()
	m := removeMachine()
	m.Files["/etc/ws/guests/lab/values.yml"] = []byte("WS_NOPE: 1\n")
	if out, _, err := removeOld(m, "yes\n"); err != nil || !strings.Contains(out, "deleted the guest old") {
		t.Errorf("a bad file: remove = %q, %v", out, err)
	}
}

func TestGuestsRemoveRefusesAListedGuestAndAnInstanceOfAnotherProfile(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Files[hostVars] = []byte(guestsFile)
	m.Results["incus list --format json"] = effecttest.Result{Out: []byte(`[{"name":"lab","profiles":["ws"]},{"name":"x","profiles":["default"]}]`)}
	if _, err := runGuests(m, "yes\n", "remove", "lab"); err == nil || !strings.Contains(err.Error(), "still names lab") {
		t.Errorf("a listed guest: %v", err)
	}
	if _, err := runGuests(m, "yes\n", "remove", "x"); err == nil || !strings.Contains(err.Error(), "no guest of ws's") {
		t.Errorf("another profile's instance: %v", err)
	}
}

// A name ends a path that root removes whole, so a name of no guest's form is refused before
// anything is read.
func TestGuestsRemoveRefusesANameOfNoGuestsForm(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"..", "", "a/b", "../../../etc"} {
		m := removeMachine()
		if _, err := runGuests(m, "yes\n", "remove", name); err == nil || !strings.Contains(err.Error(), "is no guest's name") {
			t.Errorf("remove %q = %v, want the name refused", name, err)
		}
		if len(m.Calls) > 0 {
			t.Errorf("remove %q made the calls %q, want none", name, m.Calls)
		}
	}
}
