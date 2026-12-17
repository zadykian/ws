package kind

import (
	"slices"
	"strings"
	"testing"
)

// toolsFiles are the mise files that the tests' side names beside each role's spec. The plain one
// is what a role links from a shared file.
var toolsFiles = []string{"mise.toml", "mise.guest.toml"}

// pins is a role's mise file that pins a tool by a string, by a table, and by a quoted name.
const pins = "[tools]\ngo = \"1.2.3\"\n\"go:example.com/x/cmd/y\" = \"0.4.0\"\n\n" +
	"[tools.\"github:o/r\"]\nversion = \"5.6.7\"\nbin = \"r\"\n"

// TestToolGivesTheRolesPin: tool gives the version that [tools] of one of the role's mise files
// pins, a string or a table's version. The tool's name and the file that holds it change nothing.
func TestToolGivesTheRolesPin(t *testing.T) {
	t.Parallel()
	e, _, _, _ := testEnv()
	e.ToolsFiles = toolsFiles
	for _, file := range toolsFiles {
		for tool, want := range map[string]string{"go": "1.2.3", "github:o/r": "5.6.7", "go:example.com/x/cmd/y": "0.4.0"} {
			units := loadOne(t, e, "[file.a]\npath = \"/x/{{ tool \""+tool+"\" }}\"\nsource = \"f\"\n",
				map[string]string{"f": "", file: pins})
			if got := headlines(t, units[0].Step); !slices.Contains(got, "create /x/"+want) {
				t.Errorf("%s in %s: plan = %q, want the file at /x/%s", tool, file, got, want)
			}
		}
	}
}

// TestToolReadsEachOfTheRolesFiles: one spec reads a tool of the plain file and one of the side's
// own, and a third side's file pins nothing here.
func TestToolReadsEachOfTheRolesFiles(t *testing.T) {
	t.Parallel()
	e, _, _, _ := testEnv()
	e.ToolsFiles = toolsFiles
	units := loadOne(t, e, "[file.a]\npath = \"/x/{{ tool \"go\" }}-{{ tool \"rg\" }}\"\nsource = \"f\"\n",
		map[string]string{"f": "", "mise.toml": "[tools]\nrg = \"4.5.6\"\n",
			"mise.guest.toml": "[tools]\ngo = \"1.2.3\"\n", "mise.host.toml": "[tools]\nrg = \"9.9.9\"\n"})
	if got := headlines(t, units[0].Step); !slices.Contains(got, "create /x/1.2.3-4.5.6") {
		t.Errorf("plan = %q, want the file at /x/1.2.3-4.5.6", got)
	}
}

// TestToolReadsEachRolesOwnFile: two roles that pin one tool apart each read their own pin.
func TestToolReadsEachRolesOwnFile(t *testing.T) {
	t.Parallel()
	e, _, _, _ := testEnv()
	e.ToolsFiles = toolsFiles
	spec := func(name string) string {
		return "[file." + name + "]\npath = \"/x/" + name + "/{{ tool \"go\" }}\"\nsource = \"f\"\n"
	}
	units, err := Load(e, tree(map[string]string{
		"a/units.toml.tmpl": spec("a"), "a/f": "", "a/mise.toml": "[tools]\ngo = \"1.0.0\"\n",
		"b/units.toml.tmpl": spec("b"), "b/f": "", "b/mise.guest.toml": "[tools]\ngo = \"2.0.0\"\n",
	}))
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []string{"create /x/a/1.0.0", "create /x/b/2.0.0"} {
		if got := headlines(t, units[i].Step); !slices.Contains(got, want) {
			t.Errorf("%s: plan = %q, want %q", units[i].Name, got, want)
		}
	}
}

// TestToolFailsWithNoPin: a spec that calls tool fails to load where the side names no mise file
// or the role holds none. It fails too where none of its files pins the tool, or two of them do.
// The error names the tool and the files.
func TestToolFailsWithNoPin(t *testing.T) {
	t.Parallel()
	spec := "[file.a]\npath = \"/x/{{ tool \"rg\" }}\"\nsource = \"f\"\n"
	for _, c := range []struct {
		name  string
		files []string
		texts map[string]string
		want  string
	}{
		{"no file named", nil, map[string]string{"mise.guest.toml": pins}, "tool: ws unit names no mise file of the role here"},
		{"no file", toolsFiles, nil, "tool: none of r/mise.toml, r/mise.guest.toml pins rg"},
		{"no pin", toolsFiles, map[string]string{"mise.toml": pins, "mise.guest.toml": pins},
			"tool: none of r/mise.toml, r/mise.guest.toml pins rg"},
		{"a table with no version", toolsFiles, map[string]string{"mise.guest.toml": "[tools.rg]\nbin = \"rg\"\n"},
			"tool: r/mise.guest.toml pins no version of rg"},
		{"no TOML", toolsFiles, map[string]string{"mise.toml": "[tools\n"}, "tool: r/mise.toml: "},
		{"two pins", toolsFiles, map[string]string{"mise.toml": "[tools]\nrg = \"1.0.0\"\n", "mise.guest.toml": "[tools]\nrg = \"1.0.0\"\n"},
			"tool: rg is pinned in each of r/mise.toml, r/mise.guest.toml; pin it in one"},
	} {
		e, _, _, _ := testEnv()
		e.ToolsFiles = c.files
		files := map[string]string{"r/units.toml.tmpl": spec, "r/f": ""}
		for name, text := range c.texts {
			files["r/"+name] = text
		}
		if _, err := Load(e, tree(files)); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: load = %v, want an error with %q", c.name, err, c.want)
		}
	}
}

// TestToolRendersInAFileTemplate: a file's template names a tool of each of its role's mise files,
// as a wrapper names the path of mise's install. A tool that none pins fails the plan.
func TestToolRendersInAFileTemplate(t *testing.T) {
	t.Parallel()
	e, m, _, _ := testEnv()
	e.ToolsFiles = toolsFiles
	m.Dirs["/usr/local/bin"] = 0o755
	files := map[string]string{
		"files/w.tmpl": "exec /opt/go/{{ tool \"go\" }}/rg/{{ tool \"rg\" }}\n",
		"mise.toml":    "[tools]\ngo = \"1.2.3\"\n", "mise.guest.toml": "[tools]\nrg = \"4.5.6\"\n",
	}
	units := loadOne(t, e, "[file.w]\npath = \"/usr/local/bin/w\"\ntemplate = \"files/w.tmpl\"\n", files)
	if err := run(t, e, units); err != nil || string(m.Files["/usr/local/bin/w"]) != "exec /opt/go/1.2.3/rg/4.5.6\n" {
		t.Errorf("run = %v, file %q; want the paths of both pins", err, m.Files["/usr/local/bin/w"])
	}
	files["files/w.tmpl"] = "exec {{ tool \"fd\" }}\n"
	units = loadOne(t, e, "[file.w]\npath = \"/usr/local/bin/w\"\ntemplate = \"files/w.tmpl\"\n", files)
	if _, err := units[0].Step.Plan(t.Context()); err == nil || !strings.Contains(err.Error(), "tool: none of mise.toml, mise.guest.toml pins fd") {
		t.Errorf("plan = %v, want the tool that no file pins", err)
	}
}

// TestASpecWithoutToolNeedsNoMiseFile: a role with no mise file loads where its spec calls no
// tool, whatever the side names.
func TestASpecWithoutToolNeedsNoMiseFile(t *testing.T) {
	t.Parallel()
	e, _, _, _ := testEnv()
	e.ToolsFiles = toolsFiles
	if units := loadOne(t, e, "[file.a]\npath = \"/x\"\nsource = \"f\"\n", map[string]string{"f": ""}); len(units) != 1 {
		t.Errorf("load = %q, want file/a", Names(units))
	}
}
