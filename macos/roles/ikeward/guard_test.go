package ikeward_test

import (
	"context"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/macos/roles/ikeward"
	"github.com/zadykian/ws/macos/roles/tunnel"
)

// withDaemon has lab's tunnel daemon loaded, its state at tier, or no state where tier is "-".
func withDaemon(m *effecttest.Machine, tier string) *effecttest.Machine {
	d := tunnel.For("lab")
	m.Dirs["/Library/LaunchDaemons"] = 0o755
	m.Files[d.Plist] = []byte("x")
	m.Results["launchctl print system/"+d.Label] = effecttest.Result{}
	m.Results["launchctl kill SIGHUP system/"+d.Label] = effecttest.Result{}
	if tier != "-" {
		m.Files[d.State] = []byte(stateAt(tier, ""))
	}
	return m
}

// stateAt is a daemon's state at tier, with the networks of yield taken, and a reject at each.
func stateAt(tier, yield string) string {
	return "tier=" + tier + "\nendpoint=\ninterface=utun4\nsince=0\nroutes=\nleft_out=\nyield=" + yield +
		"\nyielded=" + yield + "\n"
}

func TestGuardPassesWithNoDaemonLoaded(t *testing.T) {
	r, err := ikeward.Guard(context.Background(), effecttest.NewMachine(), "lab")
	if err != nil || !r.Passes {
		t.Errorf("Guard = %+v, %v, want a pass: no daemon routes to lab", r, err)
	}
}

func TestGuardPassesWhereNoPathAnswers(t *testing.T) {
	r, err := ikeward.Guard(context.Background(), withDaemon(effecttest.NewMachine(), "none"), "lab")
	if err != nil || !r.Passes {
		t.Errorf("Guard = %+v, %v, want a pass at tier none", r, err)
	}
}

func TestGuardRefusesWhileTheFirstRoundIsUnderWay(t *testing.T) {
	for _, tier := range []string{"-", ""} {
		r, err := ikeward.Guard(context.Background(), withDaemon(effecttest.NewMachine(), tier), "lab")
		if err != nil || r.Passes || !strings.Contains(r.Why, "its first round is under way: wait, or pass --force") {
			t.Errorf("tier %q: Guard = %+v, %v, want a refusal that says the round is under way", tier, r, err)
		}
	}
}

func TestGuardRefusesWhileTheServerMayAnswer(t *testing.T) {
	for _, tier := range []string{"lan", "cable", "remote"} {
		r, err := ikeward.Guard(context.Background(), withDaemon(effecttest.NewMachine(), tier), "lab")
		if err != nil || r.Passes || r.Tier != tier || !strings.Contains(r.Why, "lab may answer by its "+tier+" path") ||
			!strings.Contains(r.Why, "same certificate") || !strings.Contains(r.Why, "--force") {
			t.Errorf("tier %s: Guard = %+v, %v, want a refusal that names the path and the certificate", tier, r, err)
		}
	}
}

func TestGuardFailsOnAStateItCannotRead(t *testing.T) {
	m := withDaemon(effecttest.NewMachine(), "lan")
	m.Files[tunnel.For("lab").State] = []byte("since=soon\n")
	if _, err := ikeward.Guard(context.Background(), m, "lab"); err == nil {
		t.Error("Guard took a state it cannot parse")
	}
}
