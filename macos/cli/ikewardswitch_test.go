package cli

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/macos/roles/tunnel"
	"github.com/zadykian/ws/macos/values"
)

// The lines of ikeward's commands that on and off run by sudo, as the fake keys them.
const (
	ikewardStatus = "/usr/local/sbin/ikeward status"
	ikewardOn     = "/usr/local/sbin/ikeward on"
	ikewardOff    = "/usr/local/sbin/ikeward off"
)

// exitError is a command's error with its exit status, as ikeward's status gives one.
type exitError int

func (e exitError) Error() string { return "exit status " + strconv.Itoa(int(e)) }
func (e exitError) ExitCode() int { return int(e) }

// switchFixture is ws and lab, lab with ikeward's keys and its tunnel daemon loaded at tier, and
// ikeward off, each of its commands passing.
func switchFixture(tier string) (enginecli.Env, *effecttest.Machine) {
	m := effecttest.NewMachine()
	oneServer(m)
	m.Files["/etc/ws/servers/lab/values.yml"] = []byte(labKeys)
	m.Dirs["/etc/ws/servers/lab"] = 0o755
	d := tunnel.For("lab")
	m.Dirs["/Library/LaunchDaemons"] = 0o755
	m.Files[d.Plist] = []byte("x")
	m.Files[d.State] = []byte("tier=" + tier + "\nyield=\nyielded=\n")
	m.Results["launchctl print system/"+d.Label] = effecttest.Result{}
	m.Results["launchctl kill SIGHUP system/"+d.Label] = effecttest.Result{}
	m.Results[ikewardStatus] = effecttest.Result{Err: exitError(5)}
	for _, line := range []string{ikewardOn, ikewardOff} {
		m.Results[line] = effecttest.Result{}
	}
	p := fakeProcess()
	p.Machine = m
	return p, m
}

func TestIkewardOnRunsIkewardOnAndYieldsNothing(t *testing.T) {
	p, m := switchFixture("none")
	if status, _, stderr := runWs(p, "macos", "ikeward", "on"); status != 0 {
		t.Fatalf("on: status = %d, stderr = %q", status, stderr)
	}
	if !slices.Contains(m.Calls, "root "+ikewardOn) {
		t.Errorf("calls = %q, want ikeward's on", m.Calls)
	}
	if _, ok := m.Files[tunnel.YieldFile]; ok || slices.Contains(m.Calls, "root launchctl kill SIGHUP system/"+tunnel.For("lab").Label) {
		t.Errorf("on yielded the floors: calls = %q", m.Calls)
	}
}

func TestIkewardOnRefusesWhileTheKeysServerMayAnswerUnlessForced(t *testing.T) {
	p, m := switchFixture("lan")
	if status, _, stderr := runWs(p, "macos", "ikeward", "on"); status != 1 || !strings.Contains(stderr, "lab may answer by its lan path") ||
		slices.Contains(m.Calls, "root "+ikewardOn) {
		t.Errorf("on: status = %d, stderr = %q, calls = %q; want the guard's refusal", status, stderr, m.Calls)
	}
	if status, _, stderr := runWs(p, "macos", "ikeward", "on", "--force"); status != 0 || !slices.Contains(m.Calls, "root "+ikewardOn) {
		t.Errorf("on --force: status = %d, stderr = %q, calls = %q; want ikeward's on", status, stderr, m.Calls)
	}
}

func TestIkewardOnRefusesWhereNoServerHoldsTheKeys(t *testing.T) {
	p, m := switchFixture("none")
	m.Files["/etc/ws/servers/lab/values.yml"] = []byte(values.Text("WS_SLOT", "1"))
	if status, _, stderr := runWs(p, "macos", "ikeward", "on"); status != 1 || !strings.Contains(stderr, ikewardKeys) || rooted(m.Calls) {
		t.Errorf("on: status = %d, stderr = %q, calls = %q; want a refusal before sudo", status, stderr, m.Calls)
	}
}

func TestIkewardOffRunsIkewardsOffWithNoValues(t *testing.T) {
	_, m := switchFixture("none")
	p := fakeProcess()
	p.Machine = m
	delete(m.Files, "/etc/ws/values.yml")
	if status, _, stderr := runWs(p, "macos", "ikeward", "off"); status != 0 {
		t.Fatalf("off: status = %d, stderr = %q", status, stderr)
	}
	want := []string{"root " + ikewardOff}
	if got := slices.DeleteFunc(slices.Clone(m.Calls), func(c string) bool { return !strings.HasPrefix(c, "root ") }); !slices.Equal(got, want) {
		t.Errorf("off's sudo calls = %q, want %q alone", got, want)
	}
}
