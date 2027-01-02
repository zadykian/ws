package fresh_test

import (
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/engine/core/step"
	"github.com/zadykian/ws/ubuntu/roles/rolestest"
)

// specs reads the role's files that each side loads, its own mise.toml among them.
func specs(t *testing.T) fstest.MapFS {
	return rolestest.Specs(t, "fresh/units.toml.tmpl", "fresh/files/config.json.tmpl",
		"fresh/files/themes/jetbrains-dark.json", "fresh/files/fresh.tmpl", "fresh/files/ws-editor.sh", "fresh/mise.toml")
}

// pinned is specs with fakePins as the role's mise.toml.
func pinned(t *testing.T) fstest.MapFS {
	fsys := specs(t)
	fsys["fresh/mise.toml"] = &fstest.MapFile{Data: []byte(fakePins)}
	return fsys
}

// guestUnits loads the role's units on a guest with root's home.
func guestUnits(t *testing.T) (*effecttest.Machine, []kind.Unit) {
	m, us := rolestest.Units(t, pinned(t))
	m.Dirs["/root"] = 0o750
	want := []string{"file/fresh-config", "file/fresh-theme", "file/fresh-wrapper", "file/fresh-profile"}
	if got := kind.Names(us); !slices.Equal(got, want) {
		t.Fatalf("units = %v; want %v", got, want)
	}
	return m, us
}

// runUnits runs the units of the names in us as ws unit write does, or all where none is named.
func runUnits(t *testing.T, us []kind.Unit, names ...string) error {
	var list []kind.Unit
	for _, n := range names {
		list = append(list, rolestest.Unit(t, us, n))
	}
	if len(names) == 0 {
		list = us
	}
	_, err := step.Run(t.Context(), kind.Steps(list), &effecttest.Out{}, false)
	return err
}

// A link on the way is refused.
func TestFreshConfigRefusesALink(t *testing.T) {
	t.Parallel()
	m, us := guestUnits(t)
	m.Links["/root/.config"] = "/srv/target"
	for _, name := range []string{"file/fresh-config", "file/fresh-theme"} {
		if err := runUnits(t, us, name); err == nil || !strings.Contains(err.Error(), "/root/.config is a link to /srv/target") {
			t.Errorf("%s = %v, want the link refused", name, err)
		}
	}
	if len(m.Files) != 0 {
		t.Errorf("%d files, want none", len(m.Files))
	}
}

// The wrapper is root's, at 0755, and runs mise's Fresh at the role's pin, so a second plan changes
// nothing.
func TestTheWrapperIsWrittenOnce(t *testing.T) {
	t.Parallel()
	m, us := guestUnits(t)
	if err := runUnits(t, us, "file/fresh-wrapper"); err != nil {
		t.Fatal(err)
	}
	if string(m.Files["/usr/local/bin/fresh"]) != string(wrapper) || m.Modes["/usr/local/bin/fresh"] != 0o755 {
		t.Errorf("wrapper %q at %o, want the role's file at 755", m.Files["/usr/local/bin/fresh"], m.Modes["/usr/local/bin/fresh"])
	}
	if got := rolestest.Changes(t, rolestest.Unit(t, us, "file/fresh-wrapper")); len(got) != 0 {
		t.Errorf("second plan = %q, want none", got)
	}
}
