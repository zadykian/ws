package secrets_test

import (
	"os/exec"
	"strings"
	"testing"
)

// fnox passes its environment on. So the task's umask and the fetch's settings of git stay the
// task's, where the bootstrap's own git and files would take them.
func TestTaskLeavesTheBootstrapTheCallersUmaskAndNoGitSettings(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	mask, err := exec.CommandContext(t.Context(), "bash", "-c", "umask").Output()
	if err != nil {
		t.Fatal(err)
	}
	if code, out := f.run(); code != 0 {
		t.Fatalf("the task exits %d, want 0:\n%s", code, out)
	}
	want := "umask=" + strings.TrimSpace(string(mask)) + " git=\n"
	if got := f.log("mise-env"); got != want {
		t.Errorf("mise ran with %q, want %q", got, want)
	}
}

// mise loads a .miserc.toml of the directory it starts in, which can hide a config file of ws's. So
// the inputs' state and the bootstrap start in the run directory, and never in the clone.
func TestTaskStartsMiseOutsideTheClone(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	if code, out := f.run(); code != 0 {
		t.Fatalf("the task exits %d, want 0:\n%s", code, out)
	}
	if got, want := f.log("mise-cwd"), strings.Repeat(f.side+"\n", 2); got != want {
		t.Errorf("mise started in %q, want %q", got, want)
	}
}
