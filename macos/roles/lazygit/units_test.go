package lazygit_test

import (
	"os"
	"slices"
	"testing"
	"testing/fstest"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/macos/facts"
	"go.yaml.in/yaml/v3"
)

const configPath = "/Users/v/Library/Application Support/lazygit/config.yml"

// all is the role's units, in the order of its mise file.
var all = []string{"file/lazygit-delta", "file/lazygit-wrapper", "file/lazygit-config"}

// fakePins is the role's mise.toml that the tests load: lazygit at a version of its own.
const fakePins = "[tools]\n\"github:jesseduffield/lazygit\" = \"VERSION\"\n"

// macUnits loads the role's units as macRole does, with fakePins as the role's mise.toml.
func macUnits(t *testing.T, m *effecttest.Machine) map[string]kind.Unit {
	return macRole(t, m, []byte(fakePins))
}

// macRole loads the role's units on a Mac of the user v, with pins as the role's mise.toml. It
// has no delta of mise's, as no test here applies the copy.
func macRole(t *testing.T, m *effecttest.Machine, pins []byte) map[string]kind.Unit {
	fsys := fstest.MapFS{"lazygit/mise.toml": &fstest.MapFile{Data: pins}}
	for _, name := range []string{"units.toml.tmpl", "files/lazygit.tmpl", "files/config.yml.tmpl"} {
		text, err := os.ReadFile(name) //nolint:gosec // a file of the role, named above
		if err != nil {
			t.Fatal(err)
		}
		fsys["lazygit/"+name] = &fstest.MapFile{Data: text}
	}
	m.Results["id -u v"] = effecttest.Result{Out: []byte("501\n")}
	m.Results["id -g v"] = effecttest.Result{Out: []byte("20\n")}
	m.Results["dscl . -read /Users/v NFSHomeDirectory"] = effecttest.Result{Out: []byte("NFSHomeDirectory: /Users/v\n")}
	m.Dirs["/Users/v"], m.Dirs["/usr/local"] = 0o750, 0o755
	m.Owners["/Users/v"] = [2]int{501, 20}
	m.Dirs["/Users/v/Library"], m.Dirs["/Users/v/Library/Application Support"] = 0o700, 0o700
	m.Owners["/Users/v/Library"], m.Owners["/Users/v/Library/Application Support"] = [2]int{501, 20}, [2]int{501, 20}
	units, err := kind.Load(kind.Env{M: m, Out: &effecttest.Out{}, System: kind.MacOS, User: "v",
		ToolsFiles: []string{"mise.toml", "mise.macos.toml"},
		Data:       facts.Mac{User: "v", Home: "/Users/v", ToolPath: func(string) string { return "" }}}, fsys)
	if err != nil {
		t.Fatal(err)
	}
	if got := kind.Names(units); !slices.Equal(got, slices.Sorted(slices.Values(all))) {
		t.Fatalf("units = %v; want %v", got, all)
	}
	byName := map[string]kind.Unit{}
	for _, u := range units {
		byName[u.Name] = u
	}
	return byName
}

// apply plans and applies each unit of the names, in order.
func apply(t *testing.T, us map[string]kind.Unit, names ...string) {
	for _, name := range names {
		p, err := us[name].Step.Plan(t.Context())
		if err == nil {
			err = us[name].Step.Apply(t.Context(), p)
		}
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
}

// The Mac's config opens a link in the browser, as lazygit does on macOS by default.
func TestTheMacsConfigOpensALink(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	us := macUnits(t, m)
	apply(t, us, "file/lazygit-config")
	var c struct {
		OS struct {
			OpenLink string `yaml:"openLink"`
		} `yaml:"os"`
	}
	if err := yaml.Unmarshal(m.Files[configPath], &c); err != nil {
		t.Fatal(err)
	}
	if c.OS.OpenLink != "open {{link}}" {
		t.Errorf("os.openLink is %q, want open {{link}}", c.OS.OpenLink)
	}
}

// The role's own mise.toml, the shared file, pins the lazygit that the wrapper names.
func TestTheMacsPinsNameLazygit(t *testing.T) {
	t.Parallel()
	pins, err := os.ReadFile("mise.toml")
	if err != nil {
		t.Fatal(err)
	}
	apply(t, macRole(t, effecttest.NewMachine(), pins), "file/lazygit-wrapper")
}
