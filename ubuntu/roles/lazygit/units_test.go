package lazygit_test

import (
	"bytes"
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

const (
	home        = "/root"
	configPath  = home + "/.config/lazygit/config.yml"
	wrapperPath = "/usr/local/bin/lazygit"
	deltaPath   = "/usr/local/bin/delta"
)

// loadUnits loads the role's units on a machine with root's home, by name, and returns the
// config's text.
func loadUnits(t *testing.T) (*effecttest.Machine, map[string]kind.Unit, []byte) {
	fsys := fstest.MapFS{}
	for _, name := range []string{"units.toml.tmpl", "files/config.yml", "files/lazygit"} {
		text, err := os.ReadFile(name) //nolint:gosec // a file of the role, named above
		if err != nil {
			t.Fatal(err)
		}
		fsys["lazygit/"+name] = &fstest.MapFile{Data: text}
	}
	v, err := values.Parse(nil)
	if err != nil {
		t.Fatal(err)
	}
	m := effecttest.NewMachine()
	m.Results["getent passwd root"] = effecttest.Result{Out: []byte("root:x:0:0::/root:/bin/bash\n")}
	m.Dirs[home] = 0o750
	e := kind.Env{M: m, U: &effecttest.Units{}, Out: &effecttest.Out{}, Data: v}
	us, err := kind.Load(e, fsys)
	want := []string{"file/lazygit-config", "file/lazygit-delta", "file/lazygit-wrapper"}
	if err != nil || !slices.Equal(kind.Names(us), want) {
		t.Fatalf("units = %v, %v; want %v", kind.Names(us), err, want)
	}
	byName := map[string]kind.Unit{}
	for _, u := range us {
		byName[u.Name] = u
	}
	return m, byName, fsys["lazygit/files/config.yml"].Data
}

// configUnit loads the role's units, and returns the config's.
func configUnit(t *testing.T) (*effecttest.Machine, kind.Unit, []byte) {
	m, us, config := loadUnits(t)
	return m, us["file/lazygit-config"], config
}

func write(t *testing.T, u kind.Unit) error {
	_, err := step.Run(t.Context(), kind.Steps([]kind.Unit{u}), &effecttest.Out{}, false)
	return err
}

func TestLazygitConfigIsRootsAndKeepsACopy(t *testing.T) {
	m, u, config := configUnit(t)
	m.Dirs[home+"/.config"], m.Owners[home+"/.config"] = 0o755, [2]int{}
	m.Dirs[home+"/.config/lazygit"], m.Owners[home+"/.config/lazygit"] = 0o755, [2]int{}
	m.Files[configPath], m.Owners[configPath] = []byte("by hand\n"), [2]int{}
	if err := write(t, u); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(m.Files[configPath], config) || m.Owners[configPath] != [2]int{} {
		t.Errorf("config = %d bytes, owner %v; want files/config.yml, root's", len(m.Files[configPath]), m.Owners[configPath])
	}
	var copies int
	for p, data := range m.Files {
		if strings.HasPrefix(p, configPath+".") && strings.HasSuffix(p, "~") && string(data) == "by hand\n" {
			copies++
		}
	}
	if copies != 1 {
		t.Errorf("%d copies of the old config, want 1", copies)
	}
	if p, err := u.Step.Plan(t.Context()); err != nil || len(p.Changes) != 0 {
		t.Errorf("second plan = %v, %v; want none", p.Changes, err)
	}
}

func TestLazygitConfigMakesItsDirectory(t *testing.T) {
	m, u, _ := configUnit(t)
	if err := write(t, u); err != nil {
		t.Fatal(err)
	}
	for _, d := range []string{home + "/.config", home + "/.config/lazygit"} {
		if _, ok := m.Dirs[d]; !ok || m.Owners[d] != [2]int{} {
			t.Errorf("%s = %v, owner %v; want root's directory", d, m.Dirs[d], m.Owners[d])
		}
	}
	if len(m.Files) != 1 {
		t.Errorf("files %d, want the config alone, with no copy of a file that was not there", len(m.Files))
	}
}

func TestLazygitConfigRefusesALink(t *testing.T) {
	m, u, _ := configUnit(t)
	m.Links[home+"/.config"] = "/srv/target"
	if err := write(t, u); err == nil || !strings.Contains(err.Error(), home+"/.config is a link to /srv/target") {
		t.Errorf("write = %v, want the link refused", err)
	}
	if len(m.Files) != 0 {
		t.Errorf("files %v, want none", m.Files)
	}
}

// The wrapper is root's, at 0755, and a second plan of it or of delta's link changes nothing.
func TestTheWrapperAndDeltaAreWrittenOnce(t *testing.T) {
	m, us, _ := loadUnits(t)
	for _, name := range []string{"file/lazygit-wrapper", "file/lazygit-delta"} {
		if err := write(t, us[name]); err != nil {
			t.Fatal(err)
		}
		if p, err := us[name].Step.Plan(t.Context()); err != nil || len(p.Changes) != 0 {
			t.Errorf("%s: second plan = %v, %v; want none", name, p.Changes, err)
		}
	}
	owner, ok := m.Owners[wrapperPath]
	if string(m.Files[wrapperPath]) != string(wrapper(t)) || m.Modes[wrapperPath] != 0o755 || !ok || owner != [2]int{} {
		t.Errorf("wrapper %q at %o, owner %v (set %t); want the role's file at 755, root's", m.Files[wrapperPath], m.Modes[wrapperPath], owner, ok)
	}
}
