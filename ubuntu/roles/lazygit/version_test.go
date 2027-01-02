package lazygit_test

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/zadykian/ws/ubuntu/roles/rolestest"
)

// The tools' names in mise's [tools].
const (
	lazygitTool = "github:jesseduffield/lazygit"
	deltaTool   = "github:dandavison/delta"
)

// fakePins is the role's mise.toml that the tests load: both tools at a version of their own.
const fakePins = "[tools]\n\"" + deltaTool + "\" = \"VERSION\"\n\"" + lazygitTool + "\" = \"VERSION\"\n"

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
	t.Parallel()
	_, us := rolestest.Units(t, specs(t))
	for _, name := range []string{"file/lazygit-wrapper", "file/lazygit-delta"} {
		if err := write(t, rolestest.Unit(t, us, name)); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// The config runs delta by its name, which the role's link puts on the PATH.
func TestThePagerIsDeltaOnThePath(t *testing.T) {
	t.Parallel()
	var c struct {
		Git struct {
			DiffRenderers []struct{ Command string } `yaml:"diffRenderers"`
		} `yaml:"git"`
	}
	if err := yaml.Unmarshal(guestConfig(t), &c); err != nil {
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
