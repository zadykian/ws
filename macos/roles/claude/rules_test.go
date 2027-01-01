package claude_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/engine/core/resource/file"
	"github.com/zadykian/ws/engine/core/step"
	"github.com/zadykian/ws/macos/facts"
)

const macRules = "/Users/v/.claude/rules/ws-mac.md"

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

// rulesUnit loads file/claude-rules-mac on a Mac of the user v, and returns it with the lines that
// it prints.
func rulesUnit(t *testing.T, m *effecttest.Machine) (kind.Unit, *effecttest.Out) {
	m.Results["id -u v"] = effecttest.Result{Out: []byte("501\n")}
	m.Results["id -g v"] = effecttest.Result{Out: []byte("20\n")}
	m.Results["dscl . -read /Users/v NFSHomeDirectory"] = effecttest.Result{Out: []byte("NFSHomeDirectory: /Users/v\n")}
	m.Dirs["/Users/v"] = 0o750
	m.Owners["/Users/v"] = [2]int{501, 20}
	out := &effecttest.Out{}
	units, err := kind.Load(kind.Env{M: m, Out: out, Self: "/ws", System: kind.MacOS, User: "v",
		Data: facts.Mac{User: "v", Home: "/Users/v"}}, roleFiles(t))
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(units, func(u kind.Unit) bool { return u.Name == "file/claude-rules-mac" })
	if i < 0 {
		t.Fatalf("units %q lack file/claude-rules-mac", kind.Names(units))
	}
	return units[i], out
}

func runUnit(t *testing.T, u kind.Unit) {
	if _, err := step.Run(t.Context(), kind.Steps([]kind.Unit{u}), &effecttest.Out{}, false); err != nil {
		t.Fatal(err)
	}
}

// The unit writes ws-mac.md, the user's, and makes ~/.claude/rules where the link of ws.md has not.
// A second run plans nothing.
func TestMacRulesAreTheUsers(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	u, _ := rulesUnit(t, m)
	runUnit(t, u)
	want, err := os.ReadFile("files/ws-mac.md")
	if err != nil {
		t.Fatal(err)
	}
	if got := m.Files[macRules]; string(got) != string(want) || m.Owners[macRules] != [2]int{501, 20} {
		t.Errorf("ws-mac.md = %q, owner %v; want the role's file, v's", got, m.Owners[macRules])
	}
	if m.Owners["/Users/v/.claude/rules"] != [2]int{501, 20} {
		t.Errorf("~/.claude/rules owner %v, want v's", m.Owners["/Users/v/.claude/rules"])
	}
	if p, err := u.Step.Plan(t.Context()); err != nil || len(p.Changes) > 0 {
		t.Errorf("second plan = %v, %v; want none", p.Changes, err)
	}
}

// A ws-mac.md of the user's own stays, with a warning, and ws's comes once the user removes it.
func TestMacRulesKeepTheUsersFile(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Files[macRules] = []byte("mine\n")
	u, out := rulesUnit(t, m)
	runUnit(t, u)
	if got := string(m.Files[macRules]); got != "mine\n" {
		t.Errorf("ws-mac.md = %q, want the user's left", got)
	}
	if !slices.ContainsFunc(out.Lines, func(l string) bool { return strings.Contains(l, "ws-mac.md lacks the line") }) {
		t.Errorf("lines = %q, want a warning of the user's file", out.Lines)
	}
	delete(m.Files, macRules)
	runUnit(t, u)
	if !file.Ours(m.Files[macRules]) {
		t.Errorf("ws-mac.md = %q, want ws's written back", m.Files[macRules])
	}
}

// claude loads ws.md and ws-mac.md into each session on the Mac, so the two keep to 60 lines.
func TestMacRulesKeepToTheCap(t *testing.T) {
	t.Parallel()
	n := 0
	for _, name := range []string{filepath.Join("..", "..", "..", "internal", "claudecfg", "files", "rules", "ws.md"), "files/ws-mac.md"} {
		text, err := os.ReadFile(name) //nolint:gosec // a file of the tree, named above
		if err != nil {
			t.Fatal(err)
		}
		if first, _, _ := strings.Cut(string(text), "\n"); first != file.Header("<!--")+" -->" {
			t.Errorf("%s: first line %q, want ws's header", name, first)
		}
		n += strings.Count(string(text), "\n")
	}
	if n > 60 {
		t.Errorf("ws.md and ws-mac.md hold %d lines, want 60 at most", n)
	}
}
