package cli

import (
	"slices"
	"testing"

	"github.com/zadykian/ws/internal/setup/setuptest"
)

// An empty input is all that keeps a person's terminal from a unit's command, where a tool's
// question would hold the setup. The unpack before it takes the tree as its own.
func TestSetupGivesEachRunOfMiseAnEmptyInput(t *testing.T) {
	t.Parallel()
	rel := setupRelease(miseBody)
	p, m := setupProcess(rel)
	if status, stderr := runSetup(p, rel); status != 0 || !ran(m, bootstrapLine) {
		t.Fatalf("guest: status = %d, stderr = %q, calls = %q", status, stderr, m.Calls)
	}
	tree := string(setuptest.Tree(treeFiles))
	if want := []string{tree, ""}; !slices.Equal(m.Inputs, want) {
		t.Errorf("guest: %d inputs, want the tree, then an empty one", len(m.Inputs))
	}
	p, m = lackingInputs(rel)
	if status, _, stderr := runHostSetup(p, rel, "--secrets"); status != 0 || !ran(m, hostBootstrapLine) || !ran(m, hostTaskLine) {
		t.Fatalf("host: status = %d, stderr = %q, calls = %q", status, stderr, m.Calls)
	}
	if want := []string{tree, "", ""}; !slices.Equal(m.Inputs, want) {
		t.Errorf("host: %d inputs, want the tree, then two empty ones", len(m.Inputs))
	}
}
