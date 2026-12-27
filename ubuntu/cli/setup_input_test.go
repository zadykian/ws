package cli

import (
	"slices"
	"testing"
)

// An empty input is all that keeps a person's terminal from a unit's command, where a tool's
// question would hold the setup.
func TestSetupGivesEachRunOfMiseAnEmptyInput(t *testing.T) {
	t.Parallel()
	rel := setupRelease(miseBody)
	p, m := setupProcess(rel)
	if status, stderr := runSetup(p, rel); status != 0 || !ran(m, bootstrapLine) {
		t.Fatalf("guest: status = %d, stderr = %q, calls = %q", status, stderr, m.Calls)
	}
	if want := []string{""}; !slices.Equal(m.Inputs, want) {
		t.Errorf("guest: inputs = %q, want %q", m.Inputs, want)
	}
	p, m = lackingInputs(rel)
	if status, _, stderr := runHostSetup(p, rel, "--secrets"); status != 0 || !ran(m, hostBootstrapLine) || !ran(m, hostTaskLine) {
		t.Fatalf("host: status = %d, stderr = %q, calls = %q", status, stderr, m.Calls)
	}
	if want := []string{"", ""}; !slices.Equal(m.Inputs, want) {
		t.Errorf("host: inputs = %q, want %q", m.Inputs, want)
	}
}
