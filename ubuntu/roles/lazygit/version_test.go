package lazygit_test

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/pelletier/go-toml/v2"
	"go.yaml.in/yaml/v3"
)

// The tools' names in mise's [tools] on each side.
const (
	lazygitTool = "github:jesseduffield/lazygit"
	deltaTool   = "github:dandavison/delta"
)

// installs is where root's mise puts a guest's tools, each in a directory named by the tool with
// each ':' and '/' made '-'.
const installs = "/root/.local/share/mise/installs/"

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

// wrapper is the role's wrapper, the file that its unit writes.
func wrapper(t *testing.T) []byte {
	t.Helper()
	text, err := os.ReadFile("files/lazygit")
	if err != nil {
		t.Fatal(err)
	}
	return text
}

// deltaLink is where delta's link must point: mise's delta at the pinned version.
func deltaLink(t *testing.T) string {
	t.Helper()
	return installs + "github-dandavison-delta/" + pinned(t, "mise.guest.toml", deltaTool) + "/delta"
}

// program is the wrapper's line that names mise's lazygit under the user's home.
var program = regexp.MustCompile(`(?m)^lazygit="\$\{HOME:\?\}/\.local/share/mise/installs/github-jesseduffield-lazygit/([^/"]+)/lazygit"$`)

// The wrapper and delta's link name the versions of [tools], so a bump of [tools] alone fails here.
func TestTheLinksAreTheToolsVersions(t *testing.T) {
	got := program.FindSubmatch(wrapper(t))
	if want := pinned(t, "mise.guest.toml", lazygitTool); got == nil || string(got[1]) != want {
		t.Errorf("the wrapper runs lazygit %q, want mise's %s", got, want)
	}
	m, us, _ := loadUnits(t)
	if err := write(t, us["file/lazygit-delta"]); err != nil {
		t.Fatal(err)
	}
	if got := m.Links[deltaPath]; got != deltaLink(t) {
		t.Errorf("%s links to %q, want %s", deltaPath, got, deltaLink(t))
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

// schemaVersion is the version of lazygit-schema's block in .tools/run.
var schemaVersion = regexp.MustCompile(`(?m)^\s+lazygit-schema\)\n(?:\s+#.*\n)*\s+version=(\S+)$`)

// The config's test holds it to the schema of the version that both sides run.
func TestTheSchemaIsLazygitsVersion(t *testing.T) {
	text, err := os.ReadFile("../../../.tools/run")
	if err != nil {
		t.Fatal(err)
	}
	got := schemaVersion.FindSubmatch(text)
	if want := pinned(t, "mise.guest.toml", lazygitTool); got == nil || string(got[1]) != want {
		t.Errorf(".tools/run's lazygit-schema is %q, want lazygit's %s", got, want)
	}
}
