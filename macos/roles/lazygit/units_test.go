package lazygit_test

import (
	"os"
	"slices"
	"testing"
	"testing/fstest"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/macos/facts"
	"github.com/zadykian/ws/macos/roles/rolestest"
	"go.yaml.in/yaml/v3"
)

const configPath = "/Users/v/Library/Application Support/lazygit/config.yml"

// all is the role's units, in the order of its mise file.
var all = []string{"file/lazygit-delta", "file/lazygit-wrapper", "file/lazygit-config"}

// fakePins is the role's mise.toml that the tests load: lazygit at a version of its own.
const fakePins = "[tools]\n\"github:jesseduffield/lazygit\" = \"VERSION\"\n"

// macUnits loads the role's units as macRole does, with fakePins as the role's mise.toml.
func macUnits(t *testing.T, m *effecttest.Machine) []kind.Unit {
	return macRole(t, m, []byte(fakePins))
}

// macRole loads the role's units on a Mac of the user v, with pins as the role's mise.toml. It
// has no delta of mise's, as no test here applies the copy.
func macRole(t *testing.T, m *effecttest.Machine, pins []byte) []kind.Unit {
	fsys := rolestest.Specs(t, "lazygit/units.toml.tmpl", "lazygit/files/lazygit.tmpl", "lazygit/files/config.yml.tmpl")
	fsys["lazygit/mise.toml"] = &fstest.MapFile{Data: pins}
	m.Dirs["/Users/v"], m.Dirs["/usr/local"] = 0o750, 0o755
	m.Owners["/Users/v"] = [2]int{501, 20}
	m.Dirs["/Users/v/Library"], m.Dirs["/Users/v/Library/Application Support"] = 0o700, 0o700
	m.Owners["/Users/v/Library"], m.Owners["/Users/v/Library/Application Support"] = [2]int{501, 20}, [2]int{501, 20}
	units, _ := rolestest.Units(t, m, facts.Mac{User: "v", Home: "/Users/v", ToolPath: func(string) string { return "" }}, fsys)
	if got := kind.Names(units); !slices.Equal(got, slices.Sorted(slices.Values(all))) {
		t.Fatalf("units = %v; want %v", got, all)
	}
	return units
}

// The Mac's config opens a link in the browser, as lazygit does on macOS by default.
func TestTheMacsConfigOpensALink(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	rolestest.Apply(t, rolestest.Unit(t, macUnits(t, m), "file/lazygit-config"))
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
	units := macRole(t, effecttest.NewMachine(), pins)
	rolestest.Apply(t, rolestest.Unit(t, units, "file/lazygit-wrapper"))
}
