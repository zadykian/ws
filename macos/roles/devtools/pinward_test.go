package devtools_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/engine/core/step"
)

// misesPinward is where mise installs the tree's pinward.
const misesPinward = "/Users/v/.local/share/mise/installs/github-zadykian-pinward/VERSION/pinward"

// pinwardLines returns the lines of pinward's copy in /usr/local/bin and of its check.
func pinwardLines() (cp, check string) {
	const dst, tmp = "/usr/local/bin/pinward", "/usr/local/bin/.pinward.new"
	const runs = "env " + userPath + " sh -c "
	cp = runs + "test -x \"$1\" && mkdir -p /usr/local/bin && install -o root -g wheel -m 0755 \"$1\" " + tmp +
		" && mv -f " + tmp + " " + dst + " sh " + misesPinward
	check = runs + "cmp -s \"$1\" " + dst + " && [ \"$(stat -f %u:%g:%Lp " + dst + ")\" = 0:0:755 ] sh " + misesPinward
	return cp, check
}

// gpg's agent runs a pinward that the user cannot write. Root copies mise's where the user's check
// finds another, and a run with the copy in place asks for no sudo.
func TestPinwardIsRootsCopyOfMises(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	statesRun(t, m)
	cp, check := pinwardLines()
	units := macUnits(t, m)
	if _, err := step.Run(t.Context(), kind.Steps(units), &effecttest.Out{}, false); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(m.Calls, "run "+check) || !slices.Contains(m.Calls, "root "+cp) {
		t.Errorf("calls = %q, want the check %q as the user and the copy %q through sudo", m.Calls, check, cp)
	}
	m.Calls = nil
	i := slices.IndexFunc(units, func(u kind.Unit) bool { return u.Name == "state/pinward" })
	if p, err := units[i].Step.Plan(t.Context()); err != nil || len(p.Changes) > 0 {
		t.Errorf("the plan with the copy in place = %v, %v; want none", p.Changes, err)
	}
	if slices.ContainsFunc(m.Calls, func(c string) bool { return strings.HasPrefix(c, "root ") }) {
		t.Errorf("the plan with the copy in place ran %q, want nothing through sudo", m.Calls)
	}
}
