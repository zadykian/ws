package daemon

import (
	"os"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/resource/file"
)

const (
	markPush  = "run incus file push --uid 0 --gid 0 --mode 0444 - a-2/etc/ws/fork"
	rulesPush = "run incus file push --uid 0 --gid 0 --mode 0444 - a-2/root/.claude/rules/ws-fork.md"
	idPush    = "run incus file push --uid 0 --gid 0 --mode 0444 - a-2/etc/machine-id"
	bornSet   = "run incus config set a-2 user.ws.born="
)

// A create leaves the fork's own name in /etc/ws/fork, after the machine-id and before the birth.
func TestCreateLeavesTheMarkBeforeTheBirth(t *testing.T) {
	t.Parallel()
	svc, m, _ := lifecycleHost(t)
	copyResults(t, m)
	if err := svc.Copy(t.Context(), nodeOf(guestA()), nodeOf(guestA()), forkOf); err != nil {
		t.Fatal(err)
	}
	id, mark, born := called(m.Calls, idPush), called(m.Calls, markPush), called(m.Calls, bornSet)
	if id < 0 || mark < id || born < mark {
		t.Errorf("calls = %q, want the machine-id, the mark, then the birth", m.Calls)
	}
	if len(m.Inputs) != 3 || m.Inputs[1] != "a-2\n" {
		t.Errorf("inputs = %q, want the machine-id, %q and the rules", m.Inputs, "a-2\n")
	}
}

// A create leaves claude's rules of a fork after the mark, ws's file with its header, read-only.
func TestCreateLeavesTheForksRulesAfterTheMark(t *testing.T) {
	t.Parallel()
	svc, m, _ := lifecycleHost(t)
	copyResults(t, m)
	if err := svc.Copy(t.Context(), nodeOf(guestA()), nodeOf(guestA()), forkOf); err != nil {
		t.Fatal(err)
	}
	mark, rules := called(m.Calls, markPush), called(m.Calls, rulesPush)
	if mark < 0 || rules < mark {
		t.Errorf("calls = %q, want the mark, then the rules", m.Calls)
	}
	want, err := os.ReadFile("ws-fork.md")
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Inputs) != 3 || m.Inputs[2] != string(want) {
		t.Errorf("inputs = %q, want ws-fork.md last", m.Inputs)
	}
	if !file.Ours(want) {
		t.Errorf("ws-fork.md's first line lacks ws's mark: %q", want)
	}
}

// A clone of a fork holds its parent's mark, and the create replaces it by the fork's own name.
func TestTheMarkOfAForksForkIsItsOwnName(t *testing.T) {
	t.Parallel()
	svc, m, _ := lifecycleHost(t)
	m.Results["incus file push --uid 0 --gid 0 --mode 0444 - a-2-1/etc/ws/fork"] = effecttest.Result{}
	m.Results["incus file push --uid 0 --gid 0 --mode 0444 - a-2-1/root/.claude/rules/ws-fork.md"] = effecttest.Result{}
	f := Fork{Name: "a-2-1", ID: 900008, Parent: "a-2"}
	if err := markPart(svc).Created(t.Context(), f); err != nil {
		t.Fatal(err)
	}
	if len(m.Inputs) != 2 || m.Inputs[0] != "a-2-1\n" {
		t.Errorf("inputs = %q, want the fork's own name, then the rules", m.Inputs)
	}
	if called(m.Calls, "run incus file push --uid 0 --gid 0 --mode 0444 - a-2-1/etc/ws/fork") < 0 {
		t.Errorf("calls = %q, want the mark pushed to a-2-1", m.Calls)
	}
}
