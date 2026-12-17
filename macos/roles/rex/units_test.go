package rex_test

import (
	"os"
	"os/exec"
	"strconv"
	"testing"
	"testing/fstest"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/macos/facts"
)

const (
	initFile = "/Users/v/.config/rex/init.lua"
	loadLine = `dofile("/etc/ws/rex.lua")`
	loaded   = "/ws macos rex loaded"
)

// macUnits loads the role's units on a Mac of the user v, whose init.lua holds one bind of theirs.
func macUnits(t *testing.T, m *effecttest.Machine) []kind.Unit {
	fsys := fstest.MapFS{}
	for _, name := range []string{"units.toml.tmpl", "files/ws.lua"} {
		text, err := os.ReadFile(name) //nolint:gosec // a file of the role, named above
		if err != nil {
			t.Fatal(err)
		}
		fsys["rex/"+name] = &fstest.MapFile{Data: text}
	}
	m.Results["id -u v"] = effecttest.Result{Out: []byte("501\n")}
	m.Results["id -g v"] = effecttest.Result{Out: []byte("20\n")}
	m.Results["dscl . -read /Users/v NFSHomeDirectory"] = effecttest.Result{Out: []byte("NFSHomeDirectory: /Users/v\n")}
	m.Dirs["/Users/v"], m.Dirs["/Users/v/.config"], m.Dirs["/Users/v/.config/rex"], m.Dirs["/etc"] = 0o750, 0o755, 0o755, 0o755
	m.Owners["/Users/v"], m.Owners["/Users/v/.config"], m.Owners["/Users/v/.config/rex"] = [2]int{501, 20}, [2]int{501, 20}, [2]int{501, 20}
	m.Files[initFile] = []byte("rex.bind(\"ctrl+cmd+n\", \"mine\")\n")
	m.Owners[initFile] = [2]int{501, 20}
	units, err := kind.Load(kind.Env{M: m, Out: &effecttest.Out{}, Data: facts.Mac{User: "v", Home: "/Users/v"},
		System: kind.MacOS, User: "v", Self: "/ws"}, fsys)
	if err != nil {
		t.Fatal(err)
	}
	return units
}

// The module is the role's file, root's and readable by all. The load line goes above the user's
// text, which stays, and the user's own file holds it. A second plan changes nothing.
func TestRexUnitsLoadTheModule(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Results[loaded] = effecttest.Result{Err: exitStatus(1)}
	units := macUnits(t, m)
	// Each unit is planned and applied once, as the fake's has answers alike whatever the file holds.
	for _, u := range units {
		p, err := u.Step.Plan(t.Context())
		if err == nil {
			err = u.Step.Apply(t.Context(), p)
		}
		if err != nil {
			t.Fatalf("%s: %v", u.Name, err)
		}
	}
	module, err := os.ReadFile("files/ws.lua")
	if err != nil {
		t.Fatal(err)
	}
	if got := m.Files["/etc/ws/rex.lua"]; string(got) != string(module) {
		t.Errorf("/etc/ws/rex.lua = %q, want files/ws.lua", got)
	}
	if mode := m.Modes["/etc/ws/rex.lua"]; mode != 0o644 {
		t.Errorf("/etc/ws/rex.lua mode = %o, want 644", mode)
	}
	if got, want := string(m.Files[initFile]), loadLine+"\n\nrex.bind(\"ctrl+cmd+n\", \"mine\")\n"; got != want {
		t.Errorf("init.lua = %q, want %q", got, want)
	}
	if owner := m.Owners[initFile]; owner != [2]int{501, 20} {
		t.Errorf("init.lua owner = %v, want the user's", owner)
	}
	m.Results[loaded] = effecttest.Result{}
	for _, u := range units {
		if p, err := u.Step.Plan(t.Context()); err != nil || len(p.Changes) > 0 {
			t.Errorf("%s: second plan = %v, %v; want none", u.Name, p.Changes, err)
		}
	}
}

// A load line below a line of the user's lets ws's binds win over theirs. The has refuses it: the
// plan fails, and the file stays.
func TestRexInitRefusesALoadLineBelowTheUsers(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Results[loaded] = effecttest.Result{Err: exitStatus(2)}
	units := macUnits(t, m)
	text := "rex.bind(\"ctrl+cmd+n\", \"mine\")\n" + loadLine + "\n"
	m.Files[initFile] = []byte(text)
	for _, u := range units {
		if u.Name != "file/rex-init" {
			continue
		}
		if p, err := u.Step.Plan(t.Context()); err == nil {
			t.Errorf("plan = %v, want the has's refusal", p.Changes)
		}
	}
	if got := string(m.Files[initFile]); got != text {
		t.Errorf("init.lua = %q, want it as it was", got)
	}
}

// exitStatus is the error of a command that exited with code.
func exitStatus(code int) error {
	return exec.Command("sh", "-c", "exit "+strconv.Itoa(code)).Run() //nolint:gosec // a script of this test's own
}
