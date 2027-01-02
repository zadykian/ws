package lazygit_test

import (
	"bytes"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"text/template"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/engine/core/step"
	"github.com/zadykian/ws/ubuntu/roles/rolestest"
	"github.com/zadykian/ws/ubuntu/values"
	"go.yaml.in/yaml/v3"
)

const (
	home        = "/root"
	configPath  = home + "/.config/lazygit/config.yml"
	wrapperPath = "/usr/local/bin/lazygit"
	deltaPath   = "/usr/local/bin/delta"
)

// specs reads the role's files, its own mise.toml among them.
func specs(t *testing.T) fstest.MapFS {
	return rolestest.Specs(t, "lazygit/units.toml.tmpl", "lazygit/files/config.yml.tmpl", "lazygit/files/lazygit.tmpl",
		"lazygit/mise.toml")
}

// loadUnits loads the role's units on a guest with root's home, with fakePins as the role's
// mise.toml.
func loadUnits(t *testing.T) (*effecttest.Machine, []kind.Unit) {
	fsys := specs(t)
	fsys["lazygit/mise.toml"] = &fstest.MapFile{Data: []byte(fakePins)}
	m, us := rolestest.Units(t, fsys)
	m.Dirs[home] = 0o750
	want := []string{"file/lazygit-config", "file/lazygit-delta", "file/lazygit-wrapper"}
	if got := kind.Names(us); !slices.Equal(got, want) {
		t.Fatalf("units = %v; want %v", got, want)
	}
	return m, us
}

// configUnit loads the role's units, and returns the config's.
func configUnit(t *testing.T) (*effecttest.Machine, kind.Unit) {
	m, us := loadUnits(t)
	return m, rolestest.Unit(t, us, "file/lazygit-config")
}

// guestConfig is the config that the template renders for a guest.
func guestConfig(t *testing.T) []byte {
	tmpl, err := template.ParseFiles("files/config.yml.tmpl")
	if err != nil {
		t.Fatal(err)
	}
	var config bytes.Buffer
	if err := tmpl.Execute(&config, values.Default()); err != nil {
		t.Fatal(err)
	}
	return config.Bytes()
}

func write(t *testing.T, u kind.Unit) error {
	_, err := step.Run(t.Context(), kind.Steps([]kind.Unit{u}), &effecttest.Out{}, false)
	return err
}

func TestLazygitConfigIsRootsAndKeepsACopy(t *testing.T) {
	t.Parallel()
	m, u := configUnit(t)
	m.Dirs[home+"/.config"], m.Owners[home+"/.config"] = 0o755, [2]int{}
	m.Dirs[home+"/.config/lazygit"], m.Owners[home+"/.config/lazygit"] = 0o755, [2]int{}
	m.Files[configPath], m.Owners[configPath] = []byte("by hand\n"), [2]int{}
	if err := write(t, u); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(m.Files[configPath], guestConfig(t)) || m.Owners[configPath] != [2]int{} {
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
	if got := rolestest.Changes(t, u); len(got) != 0 {
		t.Errorf("second plan = %q, want none", got)
	}
}

func TestLazygitConfigMakesItsDirectory(t *testing.T) {
	t.Parallel()
	m, u := configUnit(t)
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
	m, u := configUnit(t)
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
	m, us := loadUnits(t)
	for _, name := range []string{"file/lazygit-wrapper", "file/lazygit-delta"} {
		u := rolestest.Unit(t, us, name)
		if err := write(t, u); err != nil {
			t.Fatal(err)
		}
		if got := rolestest.Changes(t, u); len(got) != 0 {
			t.Errorf("%s: second plan = %q, want none", name, got)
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
	m, u := configUnit(t)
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
