package kind

import (
	"slices"
	"strings"
	"testing"
)

// sdks is a role's data file of two archives, each with a sum by platform.
const sdks = "[[sdk]]\nversion = \"1.0.0\"\nsha256 = { linux-x64 = \"a1\", osx-arm64 = \"b1\" }\n\n" +
	"[[sdk]]\nversion = \"2.0.0\"\nsha256 = { linux-x64 = \"a2\", osx-arm64 = \"b2\" }\n"

// TestDataGivesTheRolesFile: data decodes a TOML file of the role's directory, so that a spec
// ranges over its tables and indexes a key that holds a dash.
func TestDataGivesTheRolesFile(t *testing.T) {
	t.Parallel()
	e, _, _, _ := testEnv()
	spec := "{{- range (data \"files/sdks.toml\").sdk }}\n[file.\"a-{{ .version }}\"]\n" +
		"path = \"/x/{{ .version }}/{{ index .sha256 \"linux-x64\" }}\"\nsource = \"f\"\n{{- end }}\n"
	units := loadOne(t, e, spec, map[string]string{"f": "", "files/sdks.toml": sdks})
	if got := Names(units); !slices.Equal(got, []string{"file/a-1.0.0", "file/a-2.0.0"}) {
		t.Fatalf("units = %q, want one a version", got)
	}
	for i, want := range []string{"create /x/1.0.0/a1", "create /x/2.0.0/a2"} {
		if got := headlines(t, units[i].Step); !slices.Contains(got, want) {
			t.Errorf("%s: plan = %q, want %q", units[i].Name, got, want)
		}
	}
}

// TestDataReadsEachRolesOwnFile: two roles that hold one name each read their own file.
func TestDataReadsEachRolesOwnFile(t *testing.T) {
	t.Parallel()
	e, _, _, _ := testEnv()
	spec := func(name string) string {
		return "[file." + name + "]\npath = \"/x/" + name + "/{{ (data \"d.toml\").v }}\"\nsource = \"f\"\n"
	}
	units, err := Load(e, tree(map[string]string{
		"a/units.toml.tmpl": spec("a"), "a/f": "", "a/d.toml": "v = \"1\"\n",
		"b/units.toml.tmpl": spec("b"), "b/f": "", "b/d.toml": "v = \"2\"\n",
	}))
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []string{"create /x/a/1", "create /x/b/2"} {
		if got := headlines(t, units[i].Step); !slices.Contains(got, want) {
			t.Errorf("%s: plan = %q, want %q", units[i].Name, got, want)
		}
	}
}

// TestDataFailsOnABadFile: a spec fails to load where its data file is missing or no TOML, or
// lies outside the role's directory. A key that the file lacks fails it too.
func TestDataFailsOnABadFile(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, file, key, text, want string
	}{
		{"no file", "d.toml", "v", "", "data: open r/d.toml"},
		{"no TOML", "d.toml", "v", "v = \n", "data: r/d.toml: "},
		{"a parent's file", "../d.toml", "v", "v = \"1\"\n", `data: "../d.toml" is no path below the role's directory`},
		{"an absolute path", "/d.toml", "v", "v = \"1\"\n", `data: "/d.toml" is no path below`},
		{"no key", "d.toml", "w", "v = \"1\"\n", `map has no entry for key "w"`},
	} {
		e, _, _, _ := testEnv()
		files := map[string]string{
			"r/units.toml.tmpl": "[file.a]\npath = \"/x/{{ (data \"" + c.file + "\")." + c.key + " }}\"\nsource = \"f\"\n",
			"r/f":               "",
		}
		if c.text != "" {
			files["r/d.toml"], files["d.toml"] = c.text, c.text
		}
		if _, err := Load(e, tree(files)); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: load = %v, want an error with %q", c.name, err, c.want)
		}
	}
}
