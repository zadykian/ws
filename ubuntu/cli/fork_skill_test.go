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
)

// The claude role's skill gives an agent the commands of fork and sem, so a command or a flag that
// ws lacks fails here. The role's own tests do not import ws's commands.
func TestForkSkillNamesTheForkCommands(t *testing.T) {
	t.Parallel()
	text, err := os.ReadFile(filepath.Join("..", "roles", "claude", "files", "skill-fork.md"))
	if err != nil {
		t.Fatal(err)
	}
	root := enginecli.Root(clitest.Env(), Command(clitest.Env()))
	for _, c := range []struct {
		path, says string
		flags      []string
	}{
		{"ws ubuntu guest fork run", "fork --label N --", []string{"label", "rm"}},
		{"ws ubuntu guest fork list", "ws ubuntu guest fork list", nil},
		{"ws ubuntu guest fork exec", "ws ubuntu guest fork exec N --", nil},
		{"ws ubuntu guest fork remove", "ws ubuntu guest fork remove N", []string{"force"}},
		{"ws ubuntu guest sem run", "ws ubuntu guest sem run NAME --", nil},
		{"ws ubuntu guest sem list", "ws ubuntu guest sem list", nil},
	} {
		if !strings.Contains(string(text), c.says) {
			t.Errorf("the skill lacks %q", c.says)
		}
		// Find returns the nearest group, and no error, where the command is missing.
		cmd, _, err := root.Find(strings.Fields(c.path)[1:])
		if err != nil || cmd.CommandPath() != c.path {
			t.Errorf("ws has no %s, which the skill names", c.path)
			continue
		}
		for _, flag := range c.flags {
			if cmd.Flags().Lookup(flag) == nil {
				t.Errorf("%s has no --%s, which the skill names", c.path, flag)
			}
		}
	}
	// The caps' exits come from wire, so a changed code fails here until the skill names it.
	for _, want := range []string{"fork --rm --", "--permission-mode auto", "`depth`", "WS_FORKS depth",
		"exits " + strconv.Itoa(wire.ExitNoPerm), "exits " + strconv.Itoa(wire.ExitTempFail),
		"git fetch /forks/NAME", "Run it in the background"} {
		if !strings.Contains(string(text), want) {
			t.Errorf("the skill lacks %q", want)
		}
	}
}
