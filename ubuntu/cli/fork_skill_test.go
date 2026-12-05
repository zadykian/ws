package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/cli/clitest"
)

// The claude role's skill gives an agent the commands of fork, so a flag that fork lacks fails
// here. The role's own tests do not import fork's.
func TestForkSkillNamesTheForkCommands(t *testing.T) {
	text, err := os.ReadFile(filepath.Join("..", "roles", "claude", "files", "skill-fork.md"))
	if err != nil {
		t.Fatal(err)
	}
	run := forkRun(clitest.Env(), "")
	for _, flag := range []string{"name", "rm"} {
		if run.Flags().Lookup(flag) == nil {
			t.Errorf("fork run has no --%s, which the skill names", flag)
		}
	}
	// The service's create tests pin 77 and 75, the caps' exits, which wire does not export.
	for _, want := range []string{"fork --rm --", "fork --name N --", "--permission-mode auto", "`depth`", "WS_FORKS depth",
		"exits 77", "exits 75", "ws ubuntu guest fork list", "ws ubuntu guest fork exec N --", "git fetch /forks/NAME", "Run it in the background"} {
		if !strings.Contains(string(text), want) {
			t.Errorf("the skill lacks %q", want)
		}
	}
}
