package lazygit_test

import (
	"bytes"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"text/template"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/engine/core/step"
	"github.com/zadykian/ws/ubuntu/values"
	"go.yaml.in/yaml/v3"
)

const (
	home        = "/root"
	configPath  = home + "/.config/lazygit/config.yml"
	wrapperPath = "/usr/local/bin/lazygit"
	deltaPath   = "/usr/local/bin/delta"
)

// loadUnits loads the role's units as loadRole does, with fakePins as the role's mise.toml.
func loadUnits(t *testing.T) (*effecttest.Machine, map[string]kind.Unit, []byte) {
	return loadRole(t, []byte(fakePins))
}

// loadRole loads the role's units by name, on a machine with root's home and with pins as the
// role's mise.toml. It returns the config that the template renders for a guest too.
func loadRole(t *testing.T, pins []byte) (*effecttest.Machine, map[string]kind.Unit, []byte) {
	fsys := fstest.MapFS{"lazygit/mise.toml": &fstest.MapFile{Data: pins}}
	for _, name := range []string{"units.toml.tmpl", "files/config.yml.tmpl", "files/lazygit.tmpl"} {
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
	e := kind.Env{M: m, U: &effecttest.Units{}, Out: &effecttest.Out{}, Data: v, ToolsFiles: []string{"mise.toml", "mise.guest.toml"}}
	us, err := kind.Load(e, fsys)
	want := []string{"file/lazygit-config", "file/lazygit-delta", "file/lazygit-wrapper"}
	if err != nil || !slices.Equal(kind.Names(us), want) {
		t.Fatalf("units = %v, %v; want %v", kind.Names(us), err, want)
	}
	byName := map[string]kind.Unit{}
	for _, u := range us {
		byName[u.Name] = u
	}
	tmpl, err := template.New("config").Parse(string(fsys["lazygit/files/config.yml.tmpl"].Data))
	if err != nil {
		t.Fatal(err)
	}
	var config bytes.Buffer
	if err := tmpl.Execute(&config, v); err != nil {
		t.Fatal(err)
	}
	return m, byName, config.Bytes()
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
	t.Parallel()
	m, u, config := configUnit(t)
	m.Dirs[home+"/.config"], m.Owners[home+"/.config"] = 0o755, [2]int{}
	m.Dirs[home+"/.config/lazygit"], m.Owners[home+"/.config/lazygit"] = 0o755, [2]int{}
	m.Files[configPath], m.Owners[configPath] = []byte("by hand\n"), [2]int{}
	if err := write(t, u); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(m.Files[configPath], config) || m.Owners[configPath] != [2]int{} {
		t.Errorf("config = %d bytes, owner %v; want the guest's render, root's", len(m.Files[configPath]), m.Owners[configPath])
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
	t.Parallel()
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
	t.Parallel()
	m, u, _ := configUnit(t)
	m.Links[home+"/.config"] = "/srv/target"
	if err := write(t, u); err == nil || !strings.Contains(err.Error(), home+"/.config is a link to /srv/target") {
		t.Errorf("write = %v, want the link refused", err)
	}
	if len(m.Files) != 0 {
		t.Errorf("files %v, want none", m.Files)
	}
}

// The wrapper is root's, at 0755, and names mise's lazygit at the role's pin, as delta's link does
// mise's delta. A second plan of either changes nothing.
func TestTheWrapperAndDeltaAreWrittenOnce(t *testing.T) {
	t.Parallel()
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
	if want := "lazygit=\"${HOME:?}/.local/share/mise/installs/github-jesseduffield-lazygit/VERSION/lazygit\"\n"; !strings.Contains(string(m.Files[wrapperPath]), want) {
		t.Errorf("the wrapper lacks %q", want)
	}
	if got, want := m.Links[deltaPath], "/root/.local/share/mise/installs/github-dandavison-delta/VERSION/delta"; got != want {
		t.Errorf("%s links to %q, want %s", deltaPath, got, want)
	}
}

// A guest has no browser, so the config that its unit writes copies a link, as Values.OS gives.
func TestTheGuestsConfigCopiesALink(t *testing.T) {
	t.Parallel()
	m, u, _ := configUnit(t)
	if err := write(t, u); err != nil {
		t.Fatal(err)
	}
	var c struct {
		OS struct {
			OpenLink string `yaml:"openLink"`
		} `yaml:"os"`
	}
	if err := yaml.Unmarshal(m.Files[configPath], &c); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(c.OS.OpenLink, `printf '\033]52;c;`) {
		t.Errorf("os.openLink is %q, want the OSC 52 copy", c.OS.OpenLink)
	}
}
