package ikeward_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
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

// Any status but 0 and 5 reads as failing, with its status, and names off, or install where
// ikeward holds no profile.
func TestStatusReadsAnyOtherAsFailing(t *testing.T) {
	for _, code := range []int{1, 2, 3} {
		for profile, want := range map[bool]string{true: "run ws macos ikeward off, then on",
			false: "ikeward holds no profile, as /etc/ikeward is missing: run ws macos ikeward install"} {
			m := statusMachine(exit(code), "none", "")
			if profile {
				m.Dirs[ikeward.ConfDir] = 0o755
			}
			got, out := statusOf(t, m)
			if got != 1 || !strings.Contains(out, fmt.Sprintf("ikeward: failing, as its status exits %d\n", code)) ||
				!strings.Contains(out, "ikeward says") || !strings.Contains(out, want) || strings.Contains(out, "neither") {
				t.Errorf("status %d, profile %t: exit %d, out = %q, want 1, the status and %q", code, profile, got, out, want)
			}
		}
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

func TestStatusWarnsWhereIkewardIsFailingAndTheServerAnswers(t *testing.T) {
	code, out := statusOf(t, statusMachine(exit(1), "lan", floorsText))
	if code != 1 || !strings.Contains(out, "warning: lab answers by its lan path while ikeward is failing") ||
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
	if code != 1 || !strings.Contains(out, "warning: ikeward is on, and the tunnel daemon of lab has taken no yield") {
		t.Errorf("status = %d, out = %q, want 1 and a warning", code, out)
	}
}

// A daemon with no network under the floors takes the yield and holds no reject: it yields nothing,
// and agrees with ikeward.
func TestStatusNamesNoYieldOfADaemonThatHoldsNoNetworkUnderIt(t *testing.T) {
	m := statusMachine(nil, "none", floorsText)
	d := tunnel.For("far")
	m.Files[d.Plist] = []byte("x")
	m.Files[d.State] = []byte("tier=none\nyield=" + floorsText + "\nyielded=\n")
	m.Results["launchctl print system/"+d.Label] = effecttest.Result{}
	code, out := statusOf(t, m)
	if code != 0 || !strings.Contains(out, "yield: lab "+floorsText+"\n") || strings.Contains(out, "yield: far") ||
		strings.Contains(out, "warning") {
		t.Errorf("status = %d, out = %q, want 0, lab's yield alone and no warning", code, out)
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
	if code != 1 || !strings.Contains(out, "warning: ikeward is on, and the tunnel daemon of far has taken no yield") ||
		strings.Contains(out, "daemon of lab has taken no yield") {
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
	if code != 1 || !strings.Contains(out, "warning: ikeward is off, and the tunnel daemon of lab yields") ||
		strings.Contains(out, "route delete") {
		t.Errorf("status = %d, out = %q, want 1 and a warning that names no route delete", code, out)
	}
}

// ikeward's own text names its off and route delete for a reject at a floor. While a daemon yields,
// that reject is the daemon's, and either would send its network in clear.
func TestStatusDisagreesWhereFailingHoldsAYield(t *testing.T) {
	code, out := statusOf(t, statusMachine(exit(1), "none", floorsText))
	if code != 1 || !strings.Contains(out, "warning: ikeward is failing, and the tunnel daemon of lab yields "+
		floorsText+" still: the reject routes there are the daemons', which ws macos ikeward off alone removes: "+
		"not ikeward's own off, and not route delete") {
		t.Errorf("status = %d, out = %q, want 1 and a warning that names the daemons' rejects", code, out)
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
