package zed_test

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/engine/core/step"
	"github.com/zadykian/ws/macos/facts"
	"github.com/zadykian/ws/macos/roles/rolestest"
)

const dir = "/Users/v/.config/zed"

// macUnits loads the role's units on a Mac of the user v with the servers named, and returns them
// with the lines they print.
func macUnits(t *testing.T, m *effecttest.Machine, servers ...string) ([]kind.Unit, *effecttest.Out) {
	m.Dirs["/Users/v"] = 0o750
	m.Owners["/Users/v"] = [2]int{501, 20}
	f := facts.Mac{User: "v", Home: "/Users/v"}
	for _, s := range servers {
		f.Servers = append(f.Servers, facts.Server{Name: s})
	}
	return rolestest.Units(t, m, f, rolestest.Specs(t, "zed/units.toml.tmpl", "zed/files/global_settings.json",
		"zed/files/keymap.json", "zed/files/settings.json.tmpl"))
}

func run(t *testing.T, units []kind.Unit) {
	if _, err := step.Run(t.Context(), kind.Steps(units), &effecttest.Out{}, false); err != nil {
		t.Fatal(err)
	}
}

// The seed lists each server, as the zed step's seed did.
func TestZedSeedRenders(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	units, _ := macUnits(t, m, "lab", "srv")
	run(t, units)
	want := "// Zed's own settings, which its UI writes. ws wrote this once, where none was; ws's\n" +
		"// settings are in global_settings.json, and a key set here wins over them.\n" +
		"{ \"ssh_connections\": [{ \"host\": \"lab\" }, { \"host\": \"srv\" }] }\n"
	if got := string(m.Files[dir+"/settings.json"]); got != want {
		t.Errorf("settings.json = %q, want %q", got, want)
	}
	for _, name := range []string{"global_settings.json", "keymap.json"} {
		text, err := os.ReadFile("files/" + name) //nolint:gosec // a file of the role, named above
		if err != nil {
			t.Fatal(err)
		}
		if got := m.Files[dir+"/"+name]; string(got) != string(text) || m.Owners[dir+"/"+name] != [2]int{501, 20} {
			t.Errorf("%s = %q, owner %v; want files/%s, v's", name, got, m.Owners[dir+"/"+name], name)
		}
	}
	m.Files[dir+"/settings.json"] = []byte("{ \"theme\": \"mine\" }\n")
	for _, u := range units {
		if got := rolestest.Changes(t, u); len(got) > 0 {
			t.Errorf("%s: second plan = %q, want none", u.Name, got)
		}
	}
}

// A keymap.json of the user's own is left with one warning, and ws's comes back once it goes.
func TestZedKeepsTheUsersKeymap(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Files[dir+"/keymap.json"] = []byte("[]\n")
	units, out := macUnits(t, m)
	run(t, units)
	if got := string(m.Files[dir+"/keymap.json"]); got != "[]\n" {
		t.Errorf("keymap.json = %q, want the user's left", got)
	}
	warned := slices.IndexFunc(out.Lines, func(l string) bool { return strings.Contains(l, "keymap.json lacks the line") })
	if warned < 0 {
		t.Errorf("lines = %q, want a warning of the user's keymap.json", out.Lines)
	}
	delete(m.Files, dir+"/keymap.json")
	run(t, units)
	if !strings.HasPrefix(string(m.Files[dir+"/keymap.json"]), "// Written by github.com/zadykian/ws") {
		t.Errorf("keymap.json = %q, want ws's written back", m.Files[dir+"/keymap.json"])
	}
}
