package ikeward_test

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/macos/roles/ikeward"
	"github.com/zadykian/ws/macos/roles/tunnel"
)

// statusMachine has lab's daemon loaded at tier, taking yield, and ikeward's status ending in vpn:
// nil is on, and an exit is that status.
func statusMachine(vpn error, tier, yield string) *effecttest.Machine {
	m := withDaemon(effecttest.NewMachine(), tier)
	m.Files[tunnel.For("lab").State] = []byte(stateAt(tier, yield))
	m.Results[statusLine] = effecttest.Result{Out: []byte("ikeward says\n"), Err: vpn}
	return m
}

// statusOf runs the status of lab's keys, and returns its exit status and its text.
func statusOf(t *testing.T, m *effecttest.Machine) (int, string) {
	var out bytes.Buffer
	code, err := ikeward.Switch{M: m, Out: &out}.Show(context.Background(), "lab", nil)
	if err != nil {
		t.Fatal(err)
	}
	return code, out.String()
}

func TestStatusPrintsIkewardTheYieldAndTheGuardWhereOn(t *testing.T) {
	code, out := statusOf(t, statusMachine(nil, "none", floorsText))
	if code != 0 {
		t.Errorf("status = %d, want 0", code)
	}
	for _, want := range []string{"ikeward: on", "ikeward says", "yield: lab " + floorsText, "guard: lab passes"} {
		if !strings.Contains(out, want) {
			t.Errorf("out = %q, want it to hold %q", out, want)
		}
	}
	if strings.Contains(out, "warning") {
		t.Errorf("out = %q, want no warning", out)
	}
}

func TestStatusExitsWithIkewardsStatusWhereOff(t *testing.T) {
	code, out := statusOf(t, statusMachine(exit(5), "lan", ""))
	if code != 5 || !strings.Contains(out, "ikeward: off") || !strings.Contains(out, "yield: none") {
		t.Errorf("status = %d, out = %q, want 5, off and no yield", code, out)
	}
	if strings.Contains(out, "warning") {
		t.Errorf("out = %q: a server that answers matters only while on", out)
	}
}

func TestStatusExitsOneWhereIkewardIsNeitherOnNorOff(t *testing.T) {
	code, out := statusOf(t, statusMachine(exit(1), "none", ""))
	if code != 1 || !strings.Contains(out, "ikeward: neither on nor off") || !strings.Contains(out, "ikeward says") {
		t.Errorf("status = %d, out = %q, want 1 and ikeward's own text", code, out)
	}
}

func TestStatusWarnsWhileOnWhereTheServerAnswers(t *testing.T) {
	for _, tier := range []string{"lan", "cable", "remote"} {
		code, out := statusOf(t, statusMachine(nil, tier, floorsText))
		if code != 1 || !strings.Contains(out, "warning: lab answers by its "+tier+" path") ||
			!strings.Contains(out, "ws macos ikeward off") {
			t.Errorf("tier %s: status = %d, out = %q, want 1 and a warning that names off", tier, code, out)
		}
	}
}

func TestStatusWarnsWhereIkewardIsNeitherOnNorOffAndTheServerAnswers(t *testing.T) {
	code, out := statusOf(t, statusMachine(exit(1), "lan", floorsText))
	if code != 1 || !strings.Contains(out, "warning: lab answers by its lan path while ikeward is neither on nor off") ||
		!strings.Contains(out, "ws macos ikeward off") {
		t.Errorf("status = %d, out = %q, want 1 and a warning that names off", code, out)
	}
}

func TestStatusDoesNotWarnWhereTheFirstRoundIsUnderWay(t *testing.T) {
	code, out := statusOf(t, statusMachine(nil, "", floorsText))
	if code != 0 || !strings.Contains(out, "guard: lab refuses") || strings.Contains(out, "warning") {
		t.Errorf("status = %d, out = %q, want 0 and the guard's reading alone", code, out)
	}
}

func TestStatusDisagreesWhereOnHoldsNoYield(t *testing.T) {
	code, out := statusOf(t, statusMachine(nil, "none", ""))
	if code != 1 || !strings.Contains(out, "warning: ikeward is on, and the tunnel daemon of lab yields none") {
		t.Errorf("status = %d, out = %q, want 1 and a warning", code, out)
	}
}

func TestStatusDisagreesWhereOneDaemonYieldsAndAnotherDoesNot(t *testing.T) {
	m := statusMachine(nil, "none", floorsText)
	d := tunnel.For("far")
	m.Dirs["/Library/LaunchDaemons"] = 0o755
	m.Files[d.Plist] = []byte("x")
	m.Files[d.State] = []byte(stateAt("none", ""))
	m.Results["launchctl print system/"+d.Label] = effecttest.Result{}
	code, out := statusOf(t, m)
	if code != 1 || !strings.Contains(out, "warning: ikeward is on, and the tunnel daemon of far yields none") ||
		strings.Contains(out, "daemon of lab yields none") {
		t.Errorf("status = %d, out = %q, want 1 and a warning of far alone", code, out)
	}
}

func TestStatusDoesNotDisagreeWhereOnAndTheDaemonIsInItsFirstRound(t *testing.T) {
	m := statusMachine(nil, "none", "")
	delete(m.Files, tunnel.For("lab").State)
	code, out := statusOf(t, m)
	if code != 0 || strings.Contains(out, "warning") {
		t.Errorf("status = %d, out = %q, want 0 and no warning: a daemon with no state has not settled", code, out)
	}
}

func TestStatusDisagreesWhereOffHoldsAYield(t *testing.T) {
	code, out := statusOf(t, statusMachine(exit(5), "none", floorsText))
	if code != 1 || !strings.Contains(out, "warning: ikeward is off, and the tunnel daemon of lab yields") {
		t.Errorf("status = %d, out = %q, want 1 and a warning", code, out)
	}
}

func TestStatusDisagreesWhereNeitherHoldsAYield(t *testing.T) {
	code, out := statusOf(t, statusMachine(exit(1), "none", floorsText))
	if code != 1 || !strings.Contains(out, "warning: ikeward is neither on nor off, and the tunnel daemon of lab yields") ||
		!strings.Contains(out, "ws macos ikeward off") {
		t.Errorf("status = %d, out = %q, want 1 and a warning that names off", code, out)
	}
}

func TestStatusWhereOnWithNoDaemonLoadedHasNothingToYield(t *testing.T) {
	m := statusMachine(nil, "none", "")
	m.Results["launchctl print system/"+tunnel.For("lab").Label] = effecttest.Result{Err: exit(113)}
	code, out := statusOf(t, m)
	if code != 0 || !strings.Contains(out, "yield: no tunnel daemon is loaded") || strings.Contains(out, "warning") {
		t.Errorf("status = %d, out = %q, want 0 and no warning", code, out)
	}
}

func TestStatusGoesOnWhereTheGuardsServerIsUnknown(t *testing.T) {
	var out bytes.Buffer
	code, err := ikeward.Switch{M: statusMachine(exit(5), "none", ""), Out: &out}.Show(context.Background(), "",
		errors.New("no server holds the keys"))
	if err != nil || code != 5 || !strings.Contains(out.String(), "guard: not read: no server holds the keys") {
		t.Errorf("status = %d, %v, out = %q, want 5 and the guard not read", code, err, out.String())
	}
}

func TestStatusFailsOnAStateItCannotRead(t *testing.T) {
	m := statusMachine(nil, "none", "")
	m.Files[tunnel.For("lab").State] = []byte("since=soon\n")
	if _, err := (ikeward.Switch{M: m, Out: &bytes.Buffer{}}).Show(context.Background(), "lab", nil); err == nil {
		t.Error("status took a state it cannot parse")
	}
}
