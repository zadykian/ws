package cli

import (
	"encoding/json"
	"strings"
	"testing"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/ubuntu/roles/claude"
)

// The hook that the role adds runs a command of ws, so a rename of the command fails here and not
// in a guest's session.
func TestRecordHookNamesTheCommand(t *testing.T) {
	t.Parallel()
	var hook struct {
		Hooks map[string][]struct {
			Hooks []struct{ Command string }
		}
	}
	if err := json.Unmarshal(claude.RecordHook, &hook); err != nil {
		t.Fatal(err)
	}
	command := hook.Hooks["SessionStart"][0].Hooks[0].Command
	args, ok := strings.CutPrefix(command, "/usr/local/bin/ws ")
	if !ok {
		t.Fatalf("the hook runs %q, not the machine's ws", command)
	}
	p, _ := valuesProcess("---\n")
	found, rest, err := enginecli.Root(p, Command(p)).Find(strings.Fields(args))
	if err != nil || found.Name() != "record" || len(rest) != 0 {
		t.Errorf("%q finds %q with %q left: %v", command, found.Name(), rest, err)
	}
}
