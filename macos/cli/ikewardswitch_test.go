package cli

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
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

// switchFixture is ws and lab, lab with ikeward's keys, and ikeward off, each of its commands
// passing.
func switchFixture() (enginecli.Env, *effecttest.Machine) {
	m := effecttest.NewMachine()
	oneServer(m)
	m.Files["/etc/ws/servers/lab/values.yml"] = []byte(labKeys)
	m.Dirs["/etc/ws/servers/lab"] = 0o755
	m.Results[ikewardStatus] = effecttest.Result{Err: exitError(5)}
	for _, line := range []string{ikewardOn, ikewardOff} {
		m.Results[line] = effecttest.Result{}
	}
	p := fakeProcess()
	p.Machine = m
	return p, m
}

// on reads no values and no daemon.
func TestIkewardOnRunsIkewardOnWithNoValues(t *testing.T) {
	_, m := switchFixture()
	p := fakeProcess()
	p.Machine = m
	delete(m.Files, "/etc/ws/values.yml")
	delete(m.Files, "/etc/ws/servers/lab/values.yml")
	if status, _, stderr := runWs(p, "macos", "ikeward", "on"); status != 0 {
		t.Fatalf("on: status = %d, stderr = %q", status, stderr)
	}
	if want := []string{"root " + ikewardStatus, "root " + ikewardOn}; !slices.Equal(rootedCalls(m.Calls), want) {
		t.Errorf("on's sudo calls = %q, want %q alone", rootedCalls(m.Calls), want)
	}
}

func TestIkewardOnTakesNoForce(t *testing.T) {
	p, m := switchFixture()
	if status, _, stderr := runWs(p, "macos", "ikeward", "on", "--force"); status != 2 || !strings.Contains(stderr, "force") ||
		rooted(m.Calls) {
		t.Errorf("on --force: status = %d, stderr = %q, calls = %q; want a refusal of the flag before sudo", status, stderr, m.Calls)
	}
}

// rootedCalls are the calls that ran by sudo.
func rootedCalls(calls []string) []string {
	return slices.DeleteFunc(slices.Clone(calls), func(c string) bool { return !strings.HasPrefix(c, "root ") })
}

func TestIkewardOffRunsIkewardsOffWithNoValues(t *testing.T) {
	_, m := switchFixture()
	p := fakeProcess()
	p.Machine = m
	delete(m.Files, "/etc/ws/values.yml")
	if status, _, stderr := runWs(p, "macos", "ikeward", "off"); status != 0 {
		t.Fatalf("off: status = %d, stderr = %q", status, stderr)
	}
	want := []string{"root " + ikewardOff}
	if got := rootedCalls(m.Calls); !slices.Equal(got, want) {
		t.Errorf("off's sudo calls = %q, want %q alone", got, want)
	}
}
