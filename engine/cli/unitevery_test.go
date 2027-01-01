package cli_test

import (
	"path/filepath"
	"strings"
	"testing"
)

// chain is the specs of file/a, of file/b behind it, and of file/c apart.
var chain = map[string]string{
	"r/units.toml.tmpl": fileUnit("a", "/etc/a", "") + fileUnit("b", "/etc/b", "file/a") + fileUnit("c", "/etc/c", ""),
	"r/a":               "1\n", "r/b": "2\n", "r/c": "3\n",
}

func TestUnitReadUnitsIsOneLine(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name string
		held map[string]string
		want string
	}{
		{"in sync", map[string]string{"/etc/a": "1\n", "/etc/b": "2\n", "/etc/c": "3\n"}, "units\tin-sync\n"},
		{"one due", map[string]string{"/etc/a": "1\n", "/etc/b": "2\n"}, "units\t1 due: file/c create /etc/c\n"},
		{"each due", nil, "units\t3 due: file/a create /etc/a; file/b after file/a; file/c create /etc/c\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			e, m := unitEnv(t, chain)
			for path, text := range c.held {
				m.Files[path] = []byte(text)
			}
			if status, stdout, stderr := runUnit(e, "read", "units"); status != 0 || stdout != c.want {
				t.Errorf("status = %d, stdout = %q, stderr = %q; want %q", status, stdout, stderr, c.want)
			}
		})
	}
}

// Each unit that fails is named, and none that is due, as mise stops at the plan.
func TestUnitReadUnitsNamesEachFailure(t *testing.T) {
	t.Parallel()
	bad := func(name string) string {
		return "[file." + name + "]\npath = \"/etc/" + name + "\"\ntemplate = \"bad.tmpl\"\n"
	}
	e, _ := unitEnv(t, map[string]string{
		"r/units.toml.tmpl": bad("x") + bad("y") + fileUnit("a", "/etc/a", ""), "r/a": "1\n", "r/bad.tmpl": "{{.Missing}}\n",
	})
	status, stdout, stderr := runUnit(e, "read", "units")
	why, ok := strings.CutPrefix(stdout, "units\tfails: file/x ")
	first, second, both := strings.Cut(why, "; file/y ")
	if status != 0 || !ok || !both || !strings.Contains(first, "Missing") || !strings.Contains(second, "Missing") ||
		strings.Contains(stdout, "file/a") || strings.Count(stdout, "\n") != 1 {
		t.Errorf("status = %d, stdout = %q, stderr = %q; want one line of both failures", status, stdout, stderr)
	}
}

// A run elsewhere loads the root's config alone, so its one line fails with every unit in sync too.
func TestUnitReadUnitsFailsElsewhere(t *testing.T) {
	t.Parallel()
	e, m := unitEnv(t, map[string]string{"r/units.toml.tmpl": fileUnit("a", "/etc/a", ""), "r/a": "1\n"})
	m.Files["/etc/a"] = []byte("1\n")
	// The specs' parent is no run directory here: the side's is a sibling that holds the link.
	runDir := filepath.Join(filepath.Dir(e.Pwd), "guest")
	want := "units\tfails: mise runs in " + e.Pwd + ", which loads none of the roles: run mise in " + runDir + "\n"
	if status, stdout, stderr := runUnitAt(e, runDir, "read", "units"); status != 0 || stdout != want {
		t.Errorf("in the specs' parent: status = %d, stdout = %q, stderr = %q; want %q", status, stdout, stderr, want)
	}
	e.Pwd = runDir
	if status, stdout, stderr := runUnitAt(e, runDir, "read", "units"); status != 0 || stdout != "units\tin-sync\n" {
		t.Errorf("in the run directory: status = %d, stdout = %q, stderr = %q", status, stdout, stderr)
	}
}

func TestUnitReadUnitsInNoSidesDirectoryNamesThem(t *testing.T) {
	t.Parallel()
	e, sides := twoSides(t, "", map[string]string{"r/units.toml.tmpl": fileUnit("a", "/etc/a", ""), "r/a": "1\n"})
	want := "units\tfails: mise runs in " + e.Pwd + ", which is no side's run directory: run mise in " +
		sides[0].RunDir + " or " + sides[1].RunDir + "\n"
	if status, stdout, stderr := runSides(e, sides, "read", "units"); status != 0 || stdout != want {
		t.Errorf("status = %d, stdout = %q, stderr = %q; want %q", status, stdout, stderr, want)
	}
}

// A side with no unit would set up nothing and pass, so each verb fails.
func TestUnitUnitsOfASideWithNoneFails(t *testing.T) {
	t.Parallel()
	e, _ := unitEnv(t, nil)
	none := e.Getenv("WS_ROLES") + " holds no unit of the side\n"
	if status, stdout, stderr := runUnit(e, "read", "units"); status != 0 || stdout != "units\tfails: "+none {
		t.Errorf("read: status = %d, stdout = %q, stderr = %q", status, stdout, stderr)
	}
	if status, _, stderr := runUnit(e, "write", "units"); status != 1 || !strings.HasSuffix(stderr, none) {
		t.Errorf("write: status = %d, stderr = %q", status, stderr)
	}
}

func TestUnitWriteUnitsWritesEach(t *testing.T) {
	t.Parallel()
	e, m := unitEnv(t, chain)
	m.Files["/etc/c"] = []byte("3\n")
	status, _, stderr := runUnit(e, "write", "--dry-run", "units")
	if status != 0 || m.Files["/etc/a"] != nil || !strings.HasSuffix(stderr, "would change: file/a\n") {
		t.Errorf("dry run: status = %d, a = %q, stderr = %q", status, m.Files["/etc/a"], stderr)
	}
	status, _, stderr = runUnit(e, "write", "units")
	if status != 0 || string(m.Files["/etc/a"]) != "1\n" || string(m.Files["/etc/b"]) != "2\n" ||
		!strings.HasSuffix(stderr, "changed: file/a, file/b\n") {
		t.Errorf("status = %d, a = %q, b = %q, stderr = %q", status, m.Files["/etc/a"], m.Files["/etc/b"], stderr)
	}
}

// A role's line of a unit beside the side's own gives mise both names, which ws refuses.
func TestUnitUnitsStandsAlone(t *testing.T) {
	t.Parallel()
	e, _ := unitEnv(t, chain)
	for _, verb := range []string{"read", "write"} {
		if status, stdout, stderr := runUnit(e, verb, "file/a", "units"); status != 2 || stdout != "" ||
			!strings.Contains(stderr, "units names every unit: give it alone") {
			t.Errorf("%s: status = %d, stdout = %q, stderr = %q", verb, status, stdout, stderr)
		}
	}
}
