package cli

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/cli/clitest"
	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
	"github.com/zadykian/ws/ubuntu/roles/review"
)

// The claude role's review-ask skill gives [A] the round's command and its exit codes. A command
// that ws lacks, or a changed code, fails here until the skill follows.
func TestReviewAskSkillNamesTheRoundsCommand(t *testing.T) {
	t.Parallel()
	text, err := os.ReadFile(filepath.Join("..", "roles", "claude", "files", "skill-review-ask.md"))
	if err != nil {
		t.Fatal(err)
	}
	root := enginecli.Root(clitest.Env(), Command(clitest.Env()))
	const path = "ws ubuntu guest review round"
	if cmd, _, err := root.Find(strings.Fields(path)[1:]); err != nil || cmd.CommandPath() != path {
		t.Errorf("ws has no %s, which the skill names", path)
	}
	if !strings.Contains(string(text), path+" N") {
		t.Errorf("the skill lacks %q", path+" N")
	}
	for _, code := range []int{review.ExitPosted, review.ExitFailed, review.ExitRefused, review.ExitLimit,
		wire.ExitUsage, wire.ExitUnavailable, wire.ExitNoPerm} {
		if !strings.Contains(string(text), "- "+strconv.Itoa(code)) && !strings.Contains(string(text), ", "+strconv.Itoa(code)) {
			t.Errorf("the skill names no exit %d", code)
		}
	}
	if !strings.Contains(string(text), "in the background") {
		t.Error("the skill does not run the round in the background")
	}
}
