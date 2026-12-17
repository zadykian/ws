package cli

import (
	"slices"
	"testing"
	"testing/fstest"

	"github.com/zadykian/ws/engine/cli/clitest"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/engine/core/step"
)

// TestTheMacReadsThePlainToolsFile: the Mac's tool reads a role's plain mise.toml, which a shared
// file links, beside the Mac's own file, and never a server's.
func TestTheMacReadsThePlainToolsFile(t *testing.T) {
	t.Parallel()
	file := func(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }
	roles := fstest.MapFS{
		"r/units.toml.tmpl": file("[file.a]\npath = \"/Users/v/{{ tool \"go\" }}-{{ tool \"rg\" }}\"\nsource = \"a\"\n"),
		"r/a":               file(""), "r/mise.toml": file("[tools]\nrg = \"4.5.6\"\n"),
		"r/mise.macos.toml": file("[tools]\ngo = \"1.2.3\"\n"), "r/mise.guest.toml": file("[tools]\ngo = \"9.9.9\"\n"),
	}
	f := macFacts()
	e := kind.Env{M: effecttest.NewMachine(), Out: &effecttest.Out{}, Data: f, System: kind.MacOS,
		ToolsFiles: unitSide(fakeProcess()).ToolsFiles, User: f.User}
	units, err := kind.Load(e, roles)
	if err != nil {
		t.Fatalf("the specs: %v", err)
	}
	p, err := units[0].Step.Plan(t.Context())
	var got []string
	for _, c := range p.Changes {
		got = append(got, step.Headline(c))
	}
	if want := "create /Users/v/1.2.3-4.5.6"; err != nil || !slices.Contains(got, want) {
		t.Errorf("plan = %q, %v; want %q", got, err, want)
	}
}

// TestAMacRolesPlainFileLinksSharedTools holds each of the Mac's roles' plain mise.toml, which
// every env of the Mac loads, to a link to a shared file of [tools] alone.
func TestAMacRolesPlainFileLinksSharedTools(t *testing.T) {
	t.Parallel()
	clitest.SharedTools(t, macTreeRoot, macRolesDir+"/*/mise.toml", "internal/*/tools.toml")
}
