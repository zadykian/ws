package fresh_test

import (
	"os"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/engine/core/step"
	"github.com/zadykian/ws/ubuntu/values"
)

// loadUnits loads the role's units as loadRole does, with fakePins as the role's mise.toml.
func loadUnits(t *testing.T) (*effecttest.Machine, map[string]kind.Unit) {
	return loadRole(t, []byte(fakePins))
}

// loadRole builds a machine with root's home, and loads the role's units with pins as the role's
// mise.toml.
func loadRole(t *testing.T, pins []byte) (*effecttest.Machine, map[string]kind.Unit) {
	fsys := fstest.MapFS{"fresh/mise.toml": &fstest.MapFile{Data: pins}}
	for _, name := range []string{"units.toml.tmpl", "files/config.json.tmpl", "files/themes/jetbrains-dark.json", "files/fresh.tmpl", "files/ws-editor.sh"} {
		text, err := os.ReadFile(name) //nolint:gosec // a file of the role, named above
		if err != nil {
			t.Fatal(err)
		}
		fsys["fresh/"+name] = &fstest.MapFile{Data: text}
	}
	v, err := values.Parse(nil)
	if err != nil {
		t.Fatal(err)
	}
	m := effecttest.NewMachine()
	m.Results["getent passwd root"] = effecttest.Result{Out: []byte("root:x:0:0::/root:/bin/bash\n")}
	m.Dirs["/root"] = 0o750
	e := kind.Env{M: m, U: &effecttest.Units{}, Out: &effecttest.Out{}, Data: v, ToolsFiles: []string{"mise.toml", "mise.guest.toml"}}
	us, err := kind.Load(e, fsys)
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]kind.Unit{}
	for _, u := range us {
		byName[u.Name] = u
	}
	want := []string{"file/fresh-config", "file/fresh-theme", "file/fresh-wrapper", "file/fresh-profile"}
	if got := kind.Names(us); !slices.Equal(got, want) {
		t.Fatalf("units = %v; want %v", got, want)
	}
	return m, byName
}

func runUnits(t *testing.T, us map[string]kind.Unit, names ...string) error {
	var list []kind.Unit
	for _, n := range names {
		list = append(list, us[n])
	}
	_, err := step.Run(t.Context(), kind.Steps(list), &effecttest.Out{}, false)
	return err
}

// A link on the way is refused.
func TestFreshConfigRefusesALink(t *testing.T) {
	t.Parallel()
	m, us := loadUnits(t)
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
	m, us := loadUnits(t)
	if err := runUnits(t, us, "file/fresh-wrapper"); err != nil {
		t.Fatal(err)
	}
	if string(m.Files["/usr/local/bin/fresh"]) != string(wrapper) || m.Modes["/usr/local/bin/fresh"] != 0o755 {
		t.Errorf("wrapper %q at %o, want the role's file at 755", m.Files["/usr/local/bin/fresh"], m.Modes["/usr/local/bin/fresh"])
	}
	if p, err := us["file/fresh-wrapper"].Step.Plan(t.Context()); err != nil || len(p.Changes) != 0 {
		t.Errorf("second plan = %v, %v; want none", p.Changes, err)
	}
}
