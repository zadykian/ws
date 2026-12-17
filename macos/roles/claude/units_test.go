package claude_test

import (
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/macos/facts"
)

// inPath is how the unit runs a command as the user, with the system's PATH.
const inPath = "env PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin "

// roleFiles is the role's spec and its file, as kind.Load finds them.
func roleFiles(t *testing.T) fstest.MapFS {
	fsys := fstest.MapFS{}
	for _, name := range []string{"units.toml.tmpl", "files/ws-mac.md"} {
		text, err := os.ReadFile(name) //nolint:gosec // a file of the role, named above
		if err != nil {
			t.Fatal(err)
		}
		fsys["claude/"+name] = &fstest.MapFile{Data: text}
	}
	return fsys
}

// The units run ws macos claude settings, then plugins, as the user where a check fails, and run
// nothing where the checks pass.
func TestUnitsRunTheirCommandsAsTheUser(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Results["id -u v"] = effecttest.Result{Out: []byte("501\n")}
	m.Results["id -g v"] = effecttest.Result{Out: []byte("20\n")}
	m.Results["dscl . -read /Users/v NFSHomeDirectory"] = effecttest.Result{Out: []byte("NFSHomeDirectory: /Users/v\n")}
	commands := []string{"settings", "plugins"}
	for _, c := range commands {
		m.Results[inPath+"/ws macos claude "+c+" --check"] = effecttest.Result{Err: exec.Command("sh", "-c", "exit 1").Run()}
		m.Results[inPath+"/ws macos claude "+c] = effecttest.Result{}
	}
	all, err := kind.Load(kind.Env{M: m, Out: &effecttest.Out{}, Self: "/ws", System: kind.MacOS, User: "v",
		Data: facts.Mac{User: "v", Home: "/Users/v"}}, roleFiles(t))
	units := slices.DeleteFunc(all, func(u kind.Unit) bool { return !strings.HasPrefix(u.Name, "state/") })
	if got := kind.Names(units); err != nil || !slices.Equal(got, []string{"state/claude-settings", "state/claude-plugins"}) {
		t.Fatalf("units = %q, %v; want the settings, then the plugins", got, err)
	}
	for i, u := range units {
		p, err := u.Step.Plan(t.Context())
		if err == nil {
			err = u.Step.Apply(t.Context(), p)
		}
		if err != nil || !slices.Contains(m.Calls, "run "+inPath+"/ws macos claude "+commands[i]) {
			t.Fatalf("apply %s: %v, calls %q; want the command run", u.Name, err, m.Calls)
		}
		m.Results[inPath+"/ws macos claude "+commands[i]+" --check"] = effecttest.Result{}
		if p, err := u.Step.Plan(t.Context()); err != nil || len(p.Changes) > 0 {
			t.Errorf("second plan of %s = %v, %v; want none", u.Name, p.Changes, err)
		}
	}
}
