package cli

import "testing"

// gh's login asks a person at setup's own terminal, which an input of ws's making would hide.
func TestSetupGivesMiseItsOwnInput(t *testing.T) {
	t.Parallel()
	rel := setupRelease(miseBody)
	p, m := setupProcess(rel)
	standing(m, rel)
	if status, stderr := runSetup(p, rel); status != 0 {
		t.Fatalf("status = %d, stderr = %q", status, stderr)
	}
	if indexOf(m, "run "+miseLine) < 0 || indexOf(m, "run "+appsLine) < 0 {
		t.Errorf("no bootstrap of both envs: %q", m.Calls)
	}
	if len(m.Inputs) != 0 {
		t.Errorf("inputs = %q, want none, as mise takes setup's own", m.Inputs)
	}
}
