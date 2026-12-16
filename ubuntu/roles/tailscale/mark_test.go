package tailscale

import (
	"strings"
	"testing"
)

// A run with a key marks it, whatever the node's state, so a host set up before the mark gains it.
// A second run plans nothing.
func TestUpMarksThatARunHeldTheKey(t *testing.T) {
	t.Parallel()
	m := settledNode()
	delete(m.Files, Mark)
	u, _ := upOf(m, madeUpKey)
	changes, err := u.Plan(t.Context())
	if err != nil || len(changes) != 1 || !strings.HasPrefix(changes[0].String(), "create "+Mark) {
		t.Fatalf("plan = %v, %v; want the mark alone", changes, err)
	}
	if err := changes[0].Apply(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := string(m.Files[Mark]); got != markText || m.Modes[Mark] != 0o644 {
		t.Errorf("the mark holds %q, mode %o", got, m.Modes[Mark])
	}
	if changes, err := u.Plan(t.Context()); err != nil || len(changes) != 0 {
		t.Errorf("a second plan = %v, %v; want nothing", changes, err)
	}
}

// The mark comes before up, so a failed up leaves a node that the tailnet's check fails.
func TestUpMarksBeforeItJoins(t *testing.T) {
	t.Parallel()
	m := loggedOut()
	delete(m.Files, Mark)
	u, _ := upOf(m, madeUpKey)
	changes, err := u.Plan(t.Context())
	if err != nil || len(changes) != 2 || !strings.HasPrefix(changes[0].String(), "create "+Mark) ||
		!strings.HasPrefix(changes[1].String(), "run tailscale up") {
		t.Errorf("plan = %v, %v; want the mark, then up", changes, err)
	}
}
