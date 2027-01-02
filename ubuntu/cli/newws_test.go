package cli

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"strings"
	"testing"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/internal/setup"
)

const (
	forksPID = "systemctl show -P MainPID ws-forks.service"
	mainsSum = `incus exec main -- sh -c test -e "$1" || exit 3; sha256sum -- "$1" sh /usr/local/bin/ws`
	// noForks is the socket of a host whose fork service does not run.
	noForks = "/nonexistent/forks-root.sock"
	// aCommand is the cgroup of a fork's command, which procsOf runs.
	aCommand = "/lxc.payload.main-1/system.slice/ws-run-0123456789abcdef.scope"
)

// sumOf is what sha256sum prints of a ws that holds body.
func sumOf(body string) effecttest.Result {
	return effecttest.Result{Out: fmt.Appendf(nil, "%x  /usr/local/bin/ws\n", sha256.Sum256([]byte(body)))}
}

// setUpHost is a host that a setup of this ws left, with its fork service and the guest main
// running, and the work of cgroup.
func setUpHost(rel setup.MiseRelease, cgroup string) (enginecli.Env, *effecttest.Machine) {
	p, m := hostProcess(rel)
	standing(m, rel)
	m.Files[setup.MisercPath] = setup.Miserc("host")
	m.Files[installedWs] = []byte("this ws")
	m.Results[forksPID] = effecttest.Result{Out: []byte("77\n")}
	m.Links["/proc/77/exe"] = installedWs
	m.Results["incus list --columns ns --format json"] = effecttest.Result{Out: []byte(`[{"name":"main","status":"Running","profiles":["ws"]}]`)}
	m.Results[mainsSum] = sumOf("this ws")
	procsOf(m, cgroup)
	return p, m
}

// bringing is each way that a host's setup brings a new ws, or cannot tell.
var bringing = map[string]func(*effecttest.Machine){
	"the fork service runs the file before": func(m *effecttest.Machine) { m.Links["/proc/77/exe"] = installedWs + " (deleted)" },
	"the fork service does not read":        func(m *effecttest.Machine) { delete(m.Results, forksPID) },
	"the tree differs from this ws's":       func(m *effecttest.Machine) { m.Files["/opt/ws/mise.toml"] = []byte("# another's\n") },
	"main holds another ws":                 func(m *effecttest.Machine) { m.Results[mainsSum] = sumOf("another ws") },
	"main does not answer":                  func(m *effecttest.Machine) { m.Results[mainsSum] = effecttest.Result{Err: errors.New("hangs")} },
}

// A setup that brings a new ws names the work and writes nothing. The flag goes ahead, as does a
// host where no work runs.
func TestHostSetupRefusesANewWSWhileWorkRuns(t *testing.T) {
	t.Parallel()
	rel := setupRelease(miseBody)
	for name, bring := range bringing {
		p, m := setUpHost(rel, aCommand)
		bring(m)
		status, _, stderr := runHostSetup(p, rel)
		if status != 1 || !strings.Contains(stderr, "main-1: make, pid 50, in a command of fork exec\n") || !strings.Contains(stderr, "pass --cut-work") {
			t.Errorf("%s: status = %d, stderr = %q; want the work named", name, status, stderr)
		}
		if ran(m, hostBootstrapLine) || indexOf(m, "run "+unpack) >= 0 || indexOf(m, "atomic ") >= 0 {
			t.Errorf("%s: calls = %q, want no write", name, m.Calls)
		}

		p, m = setUpHost(rel, aCommand)
		bring(m)
		if status, _, stderr := runHostSetup(p, rel, "--cut-work"); status != 0 || !ran(m, hostBootstrapLine) {
			t.Errorf("%s: --cut-work: status = %d, stderr = %q; want the bootstrap run", name, status, stderr)
		}

		p, m = setUpHost(rel, "")
		bring(m)
		if status, _, stderr := runHostSetup(p, rel); status != 0 || !ran(m, hostBootstrapLine) {
			t.Errorf("%s: no work: status = %d, stderr = %q; want the bootstrap run", name, status, stderr)
		}
	}
}

// A setup that brings no new ws asks nothing, nor does a plan, which writes nothing.
func TestHostSetupAsksNothingWhereItBringsNoNewWS(t *testing.T) {
	t.Parallel()
	rel := setupRelease(miseBody)
	for name, mend := range map[string]func(*effecttest.Machine) []string{
		"this ws everywhere": func(*effecttest.Machine) []string { return nil },
		"a tree in place": func(m *effecttest.Machine) []string {
			m.Files["/opt/ws/mise.toml"] = []byte("# another's\n")
			return []string{"--in-place"}
		},
		"no tree yet": func(m *effecttest.Machine) []string {
			delete(m.Dirs, "/opt/ws")
			return nil
		},
		"a fork service that ends": func(m *effecttest.Machine) []string {
			delete(m.Links, "/proc/77/exe")
			return nil
		},
		"a guest before its first setup": func(m *effecttest.Machine) []string {
			m.Results[mainsSum] = effecttest.Result{Err: effecttest.ExitError(3)}
			return nil
		},
		"a stopped guest": func(m *effecttest.Machine) []string {
			m.Results["incus list --columns ns --format json"] = effecttest.Result{Out: []byte(`[{"name":"main","status":"Stopped","profiles":["ws"]}]`)}
			return nil
		},
		"a plan": func(m *effecttest.Machine) []string {
			m.Links["/proc/77/exe"] = installedWs + " (deleted)"
			m.Results[hostPlanLine] = effecttest.Result{}
			return []string{"--plan"}
		},
	} {
		p, m := setUpHost(rel, aCommand)
		args := mend(m)
		if status, _, stderr := runHostSetup(p, rel, args...); status != 0 {
			t.Errorf("%s: status = %d, stderr = %q; want 0", name, status, stderr)
		}
		if indexOf(m, "stat /proc/self") >= 0 {
			t.Errorf("%s: calls = %q, want no probe", name, m.Calls)
		}
	}
}

// Root reads each file of the tree to tell a new one, so a tree that the guard refuses is read by
// none. Its refusal comes before any word of work, which --cut-work would not mend.
func TestHostSetupGuardsTheTreeBeforeItAsksForWork(t *testing.T) {
	t.Parallel()
	rel := setupRelease(miseBody)
	p, m := setUpHost(rel, aCommand)
	m.Modes["/opt/ws/mise.toml"] = 0o666
	status, _, stderr := runHostSetup(p, rel)
	if status != 1 || !strings.Contains(stderr, "/opt/ws/mise.toml is of uid 0, with mode 666") || strings.Contains(stderr, "work runs here") {
		t.Errorf("status = %d, stderr = %q; want the tree refused, and no word of work", status, stderr)
	}
	if indexOf(m, "read root /opt/ws/") >= 0 {
		t.Errorf("calls = %q, want no read of the tree's files", m.Calls)
	}
}

// A clone in the tree's place is refused before any word of work too, as no flag replaces it.
func TestHostSetupRefusesACloneBeforeItAsksForWork(t *testing.T) {
	t.Parallel()
	rel := setupRelease(miseBody)
	p, m := setUpHost(rel, aCommand)
	m.Dirs["/opt/ws/.git"] = 0o755
	status, _, stderr := runHostSetup(p, rel)
	if status != 1 || !strings.Contains(stderr, "/opt/ws holds a git repository") || strings.Contains(stderr, "work runs here") {
		t.Errorf("status = %d, stderr = %q; want the clone refused, and no word of work", status, stderr)
	}
	if indexOf(m, "stat /proc/self") >= 0 || indexOf(m, "atomic ") >= 0 {
		t.Errorf("calls = %q, want no probe and no write", m.Calls)
	}
}

// A probe that fails and finds no work refuses by its fault, and claims no work.
func TestHostSetupNamesTheFaultWhereItCannotTellWork(t *testing.T) {
	t.Parallel()
	rel := setupRelease(miseBody)
	p, m := setUpHost(rel, "")
	delete(m.Dirs, "/proc")
	m.Links["/proc/77/exe"] = installedWs + " (deleted)"
	status, _, stderr := runHostSetup(p, rel)
	for _, want := range []string{"cannot tell whether work runs here", "read the processes: ", "mend that", "pass --cut-work"} {
		if status != 1 || !strings.Contains(stderr, want) {
			t.Errorf("status = %d, stderr = %q; want a refusal with %q", status, stderr, want)
		}
	}
	if strings.Contains(stderr, "once that ends") || ran(m, hostBootstrapLine) {
		t.Errorf("stderr = %q, calls = %q; want no claim of work, and no bootstrap", stderr, m.Calls)
	}
}

// The setup of a guest asks for that guest's work alone, told by its init's cgroup, and only where the
// guest holds another ws.
func TestGuestsSetupRefusesANewWSWhileTheGuestWorks(t *testing.T) {
	t.Parallel()
	const labsSum = `incus exec lab -- sh -c test -e "$1" || exit 3; sha256sum -- "$1" sh /usr/local/bin/ws`
	const command = "/system.slice/ws-run-0123456789abcdef.scope"
	const running = `[{"name":"lab","status":"Running","state":{"pid":60}}]`
	other, asked := sumOf("another ws"), "lab: make, pid 50, in a command of fork exec\n"
	up := effecttest.Result{Out: []byte(running)}
	for _, c := range []struct {
		name, init, cgroup, flag string
		sum, read                effecttest.Result
		refused                  string
	}{
		{"its work", "lab", "/lxc.payload.lab" + command, "", other, up, asked},
		{"its work under a name with a number", "lab-1", "/lxc.payload.lab-1" + command, "", other, up, asked},
		{"a guest that does not answer", "lab", "/lxc.payload.lab" + command, "", effecttest.Result{Err: errors.New("hangs")}, up, asked},
		{"no init", "", "", "", other, up, "cannot tell whether work runs here, which a new ws or its tree may cut: find the processes of lab"},
		{"a guest that Incus gives in part", "lab", "/lxc.payload.lab" + command, "", other,
			effecttest.Result{Out: []byte(`[{"name":"lab","status":"Error"}]`)}, "the instance lab: incus cannot read it now, as while it stops"},
		{"a read of Incus that fails", "lab", "/lxc.payload.lab" + command, "", other, effecttest.Result{Err: errors.New("incusd is down")}, "incusd is down"},
		{"its fork's work", "lab", "/lxc.payload.lab-1" + command, "", other, up, ""},
		{"the host's ws", "lab", "/lxc.payload.lab" + command, "", sumOf("binary"), up, ""},
		{"the flag", "lab", "/lxc.payload.lab" + command, "--cut-work", other, up, ""},
	} {
		m := effecttest.NewMachine()
		m.Files[hostVars] = []byte(guestsFile)
		m.Files[installedWs] = []byte("binary")
		m.Results["incus list --columns ns --format json"] = effecttest.Result{Out: []byte(`[{"name":"lab","status":"Running","profiles":["ws"]}]`)}
		m.Results["incus list name=lab --format json"] = c.read
		m.Results[labsSum] = c.sum
		procsOf(m, c.cgroup)
		if c.init != "" {
			m.Files["/proc/60/cgroup"] = []byte("0::/lxc.payload." + c.init + "/init.scope\n")
		}
		args := []string{"setup", "lab"}
		if c.flag != "" {
			args = append(args, c.flag)
		}
		_, err := runGuests(m, "", args...)
		if err == nil {
			t.Fatalf("%s: the setup of a machine with no mise went on to its end", c.name)
		}
		refused := strings.Contains(err.Error(), "pass --cut-work")
		if refused != (c.refused != "") || !strings.Contains(err.Error(), c.refused) {
			t.Errorf("%s: err = %v, want a refusal with %q", c.name, err, c.refused)
		}
		if refused && indexOf(m, "run incus file push") >= 0 {
			t.Errorf("%s: calls = %q, want no push", c.name, m.Calls)
		}
	}
}

// A host before its first setup runs neither the fork service nor Incus, so a login's work holds
// nothing.
func TestTheFirstSetupOfAHostPassesWithNoFlag(t *testing.T) {
	t.Parallel()
	rel := setupRelease(miseBody)
	p, m := hostProcess(rel)
	procsOf(m, "/user.slice/user-0.slice/session-3.scope")
	if status, _, stderr := runHostSetup(p, rel); status != 0 || !ran(m, hostBootstrapLine) {
		t.Errorf("status = %d, stderr = %q; want the bootstrap run", status, stderr)
	}
}

// A guest's own setup takes no flag, as the command that brought its ws has asked.
func TestGuestSetupRefusesCutWorkAsAnUnknownFlag(t *testing.T) {
	t.Parallel()
	rel := setupRelease(miseBody)
	p, m := setupProcess(rel)
	if status, stderr := runSetup(p, rel, "--cut-work"); status != 2 || !strings.Contains(stderr, "unknown flag: --cut-work") {
		t.Errorf("status = %d, stderr = %q", status, stderr)
	}
	leftNothing(t, m, false)
}
