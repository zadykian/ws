package lazygit_test

import (
	"bytes"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/pelletier/go-toml/v2"
	"go.yaml.in/yaml/v3"
)

// The tools' names in mise's [tools].
const (
	lazygitTool = "github:jesseduffield/lazygit"
	deltaTool   = "github:dandavison/delta"
)

// fakePins is the role's mise.toml that the tests load: both tools at a version of their own.
const fakePins = "[tools]\n\"" + deltaTool + "\" = \"VERSION\"\n\"" + lazygitTool + "\" = \"VERSION\"\n"

// pinned is the version of tool that the mise config at path pins.
func pinned(t *testing.T, path, tool string) string {
	t.Helper()
	text, err := os.ReadFile(path) //nolint:gosec // a mise config of the tree, named by the test
	if err != nil {
		t.Fatal(err)
	}
	var c struct {
		Tools map[string]string `toml:"tools"`
	}
	if err := toml.Unmarshal(text, &c); err != nil {
		t.Fatal(err)
	}
	if c.Tools[tool] == "" {
		t.Fatalf("%s pins no %s", path, tool)
	}
	return c.Tools[tool]
}

// wrapper is the role's wrapper as its unit writes it with fakePins: the template, with lazygit's
// version.
func wrapper(t *testing.T) []byte {
	t.Helper()
	text, err := os.ReadFile("files/lazygit.tmpl")
	if err != nil {
		t.Fatal(err)
	}
	return bytes.ReplaceAll(text, []byte(`{{ tool "`+lazygitTool+`" }}`), []byte("VERSION"))
}

// The role's own mise.toml, the shared file, pins both tools that the wrapper and delta's link
// name, so each unit writes.
func TestTheRolesPinsNameBothTools(t *testing.T) {
	pins, err := os.ReadFile("mise.toml")
	if err != nil {
		t.Fatal(err)
	}
	_, us, _ := loadRole(t, pins)
	for _, name := range []string{"file/lazygit-wrapper", "file/lazygit-delta"} {
		if err := write(t, us[name]); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// The config runs delta by its name, which the role's link puts on the PATH.
func TestThePagerIsDeltaOnThePath(t *testing.T) {
	_, _, config := loadUnits(t)
	var c struct {
		Git struct {
			DiffRenderers []struct{ Command string } `yaml:"diffRenderers"`
		} `yaml:"git"`
	}
	if err := yaml.Unmarshal(config, &c); err != nil {
		t.Fatal(err)
	}
	if len(c.Git.DiffRenderers) != 1 {
		t.Fatalf("diffRenderers %v", c.Git.DiffRenderers)
	}
	name, _, _ := strings.Cut(c.Git.DiffRenderers[0].Command, " ")
	if "/usr/local/bin/"+name != deltaPath {
		t.Errorf("the pager runs %q, want delta, at %s", name, deltaPath)
	}
}

// schemaVersion is the version of lazygit-schema's line in .tools/gate-pins.txt.
var schemaVersion = regexp.MustCompile(`(?m)^lazygit-schema (\S+) `)

// The config's test holds it to the schema of the version that both sides run.
func TestTheSchemaIsLazygitsVersion(t *testing.T) {
	text, err := os.ReadFile("../../../.tools/gate-pins.txt")
	if err != nil {
		t.Fatal(err)
	}
	got := schemaVersion.FindSubmatch(text)
	if want := pinned(t, "mise.toml", lazygitTool); got == nil || string(got[1]) != want {
		t.Errorf(".tools/gate-pins.txt's lazygit-schema is %q, want lazygit's %s", got, want)
	}
}
