package claude_test

import (
	"os"
	"os/exec"
	"slices"
	"testing"
	"testing/fstest"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/macos/facts"
)

// inPath is how the unit runs a command as the user, with the system's PATH.
const inPath = "env PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin "

// The unit runs ws macos claude settings as the user where its check fails, and runs nothing where
// the check passes.
func TestUnitRunsTheSettingsCommandAsTheUser(t *testing.T) {
	text, err := os.ReadFile("units.toml.tmpl")
	if err != nil {
		t.Fatal(err)
	}
	m := effecttest.NewMachine()
	m.Results["id -u v"] = effecttest.Result{Out: []byte("501\n")}
	m.Results["id -g v"] = effecttest.Result{Out: []byte("20\n")}
	m.Results["dscl . -read /Users/v NFSHomeDirectory"] = effecttest.Result{Out: []byte("NFSHomeDirectory: /Users/v\n")}
	m.Results[inPath+"/ws macos claude settings --check"] = effecttest.Result{Err: exec.Command("sh", "-c", "exit 1").Run()}
	m.Results[inPath+"/ws macos claude settings"] = effecttest.Result{}
	units, err := kind.Load(kind.Env{M: m, Out: &effecttest.Out{}, Self: "/ws", System: kind.MacOS, User: "v",
		Data: facts.Mac{User: "v", Home: "/Users/v"}}, fstest.MapFS{"claude/units.toml.tmpl": &fstest.MapFile{Data: text}})
	if err != nil || len(units) != 1 || units[0].Name != "state/claude-settings" {
		t.Fatalf("units = %v, %v; want state/claude-settings", units, err)
	}
	p, err := units[0].Step.Plan(t.Context())
	if err == nil {
		err = units[0].Step.Apply(t.Context(), p)
	}
	if err != nil || !slices.Contains(m.Calls, "run "+inPath+"/ws macos claude settings") {
		t.Fatalf("apply: %v, calls %q; want the command run", err, m.Calls)
	}
	m.Results[inPath+"/ws macos claude settings --check"] = effecttest.Result{}
	if p, err := units[0].Step.Plan(t.Context()); err != nil || len(p.Changes) > 0 {
		t.Errorf("second plan = %v, %v; want none", p.Changes, err)
	}
}
