package kind

import (
	"slices"
	"strings"
	"testing"
)

// toolsFile is the mise file that the tests' side names, beside each role's spec.
const toolsFile = "mise.guest.toml"

// pins is a role's mise file that pins a tool by a string, by a table, and by a quoted name.
const pins = "[tools]\ngo = \"1.2.3\"\n\"go:example.com/x/cmd/y\" = \"0.4.0\"\n\n" +
	"[tools.\"github:o/r\"]\nversion = \"5.6.7\"\nbin = \"r\"\n"

// TestToolGivesTheRolesPin: tool gives the version that [tools] of the role's own mise file pins,
// a string or a table's version, whatever the tool's name holds.
func TestToolGivesTheRolesPin(t *testing.T) {
	e, _, _, _ := testEnv()
	e.ToolsFile = toolsFile
	for tool, want := range map[string]string{"go": "1.2.3", "github:o/r": "5.6.7", "go:example.com/x/cmd/y": "0.4.0"} {
		units := loadOne(t, e, "[file.a]\npath = \"/x/{{ tool \""+tool+"\" }}\"\nsource = \"f\"\n",
			map[string]string{"f": "", toolsFile: pins})
		if got := headlines(t, units[0].Step); !slices.Contains(got, "create /x/"+want) {
			t.Errorf("%s: plan = %q, want the file at /x/%s", tool, got, want)
		}
	}
}

// TestToolReadsEachRolesOwnFile: two roles that pin one tool apart each read their own pin.
func TestToolReadsEachRolesOwnFile(t *testing.T) {
	e, _, _, _ := testEnv()
	e.ToolsFile = toolsFile
	spec := func(name string) string {
		return "[file." + name + "]\npath = \"/x/" + name + "/{{ tool \"go\" }}\"\nsource = \"f\"\n"
	}
	units, err := Load(e, tree(map[string]string{
		"a/units.toml.tmpl": spec("a"), "a/f": "", "a/" + toolsFile: "[tools]\ngo = \"1.0.0\"\n",
		"b/units.toml.tmpl": spec("b"), "b/f": "", "b/" + toolsFile: "[tools]\ngo = \"2.0.0\"\n",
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

// TestToolFailsWithNoPin: a spec that calls tool fails to load where the side names no mise file,
// the role holds none, or its [tools] pins no version of the tool. The error names the tool and
// the file.
func TestToolFailsWithNoPin(t *testing.T) {
	spec := "[file.a]\npath = \"/x/{{ tool \"rg\" }}\"\nsource = \"f\"\n"
	for _, c := range []struct {
		name, file, text, want string
	}{
		{"no file named", "", pins, "tool: ws unit names no mise file of the role here"},
		{"no file", toolsFile, "", "r/" + toolsFile},
		{"no pin", toolsFile, pins, "tool: r/" + toolsFile + " pins no version of rg"},
		{"a table with no version", toolsFile, "[tools.rg]\nbin = \"rg\"\n", "pins no version of rg"},
		{"no TOML", toolsFile, "[tools\n", "tool: r/" + toolsFile + ": "},
	} {
		e, _, _, _ := testEnv()
		e.ToolsFile = c.file
		files := map[string]string{"r/units.toml.tmpl": spec, "r/f": ""}
		if c.text != "" {
			files["r/"+toolsFile] = c.text
		}
		if _, err := Load(e, tree(files)); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: load = %v, want an error with %q", c.name, err, c.want)
		}
	}
}

// TestASpecWithoutToolNeedsNoMiseFile: a role with no mise file loads where its spec calls no
// tool, whatever the side names.
func TestASpecWithoutToolNeedsNoMiseFile(t *testing.T) {
	e, _, _, _ := testEnv()
	e.ToolsFile = toolsFile
	if units := loadOne(t, e, "[file.a]\npath = \"/x\"\nsource = \"f\"\n", map[string]string{"f": ""}); len(units) != 1 {
		t.Errorf("load = %q, want file/a", Names(units))
	}
}
