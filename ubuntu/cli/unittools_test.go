package cli

import (
	"slices"
	"testing"
	"testing/fstest"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/cli/clitest"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/engine/core/step"
)

// TestEachSideReadsThePlainToolsFile: each side's tool reads a role's plain mise.toml, which a
// shared file links, beside the side's own file, and never the other side's.
func TestEachSideReadsThePlainToolsFile(t *testing.T) {
	t.Parallel()
	file := func(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }
	roles := fstest.MapFS{
		"r/units.toml.tmpl": file("[file.a]\npath = \"/etc/{{ tool \"go\" }}-{{ tool \"rg\" }}\"\nsource = \"a\"\n"),
		"r/a":               file(""), "r/mise.toml": file("[tools]\nrg = \"4.5.6\"\n"),
		"r/mise.guest.toml": file("[tools]\ngo = \"1.2.3\"\n"), "r/mise.host.toml": file("[tools]\ngo = \"9.9.9\"\n"),
	}
	for side, want := range map[string]string{"guest": "create /etc/1.2.3-4.5.6", "host": "create /etc/9.9.9-4.5.6"} {
		s := sideOf(side)
		e := kind.Env{M: effecttest.NewMachine(), U: &effecttest.Units{}, Out: &effecttest.Out{}, Side: s.Name,
			Self: selfPath, ToolsFiles: s.ToolsFiles}
		units, err := kind.Load(e, enginecli.SideRoles(roles, s.RoleFile))
		if err != nil {
			t.Fatalf("the %s's specs: %v", side, err)
		}
		if got, err := planned(t, map[string]step.Step{"a": units[0].Step}, "a"); err != nil || !slices.Contains(got, want) {
			t.Errorf("the %s's plan = %q, %v; want %q", side, got, err, want)
		}
	}
}

// TestARolesPlainFileLinksSharedTools holds each role's plain mise.toml, which the host and every
// guest load, to a link to a shared file of [tools] alone.
func TestARolesPlainFileLinksSharedTools(t *testing.T) {
	t.Parallel()
	clitest.SharedTools(t, treeRoot, rolesDir+"/*/mise.toml", "internal/*/tools.toml")
}
