package clitest

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// recorder keeps the errors that a check reports, so that a test can expect them; the rest of
// testing.TB is the running test's.
type recorder struct {
	testing.TB
	errs []string
}

func (r *recorder) Errorf(format string, args ...any) {
	r.errs = append(r.errs, fmt.Sprintf(format, args...))
}

// TestLinksRolesNamesAFileOrAnotherTarget holds a side's link to its directory of roles, with
// directories alone in it.
func TestLinksRolesNamesAFileOrAnotherTarget(t *testing.T) {
	t.Parallel()
	side := t.TempDir()
	if err := os.MkdirAll(filepath.Join(side, "roles", "frame"), 0o750); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(side, "conf.d")
	if err := os.Symlink("roles", link); err != nil {
		t.Fatal(err)
	}
	r := &recorder{TB: t}
	if LinksRoles(r, link, "roles"); len(r.errs) != 0 {
		t.Errorf("a link to roles of directories alone: %v", r.errs)
	}
	if LinksRoles(r, link, "other"); len(r.errs) != 1 {
		t.Errorf("a link elsewhere gives %v, want one error", r.errs)
	}
	if err := os.WriteFile(filepath.Join(side, "roles", "mise.toml"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	r = &recorder{TB: t}
	if LinksRoles(r, link, "roles"); len(r.errs) != 1 {
		t.Errorf("a file beside the roles gives %v, want one error", r.errs)
	}
}

// TestSharedToolsNamesAFileOrALinkElsewhere passes a role's relative link to a shared file of
// [tools] alone, and fails a plain file, an absolute link, a link elsewhere and a wider target.
func TestSharedToolsNamesAFileOrALinkElsewhere(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	write := func(name, text string) {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(root, name)), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	link := func(name, to string) {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(root, name)), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(to, filepath.Join(root, name)); err != nil {
			t.Fatal(err)
		}
	}
	write("internal/a/tools.toml", "[tools]\na = \"1.0.0\"\n")
	write("internal/b/tools.toml", "[tools]\nb = \"1.0.0\"\n[env]\nB = \"1\"\n")
	write("other/tools.toml", "[tools]\nc = \"1.0.0\"\n")
	write("roles/plain/mise.toml", "[tools]\nd = \"1.0.0\"\n")
	link("roles/good/mise.toml", "../../internal/a/tools.toml")
	link("roles/wide/mise.toml", "../../internal/b/tools.toml")
	link("roles/away/mise.toml", "../../other/tools.toml")
	link("roles/abs/mise.toml", filepath.Join(root, "internal/a/tools.toml"))
	for role, errs := range map[string]int{"good": 0, "wide": 1, "away": 1, "abs": 1, "plain": 1} {
		r := &recorder{TB: t}
		if SharedTools(r, root, filepath.Join(root, "roles", role, "mise.toml"), "internal/*/tools.toml"); len(r.errs) != errs {
			t.Errorf("roles/%s: %v, want %d errors", role, r.errs, errs)
		}
	}
}

// TestUnitsLineNamesALostLineOrAUnit passes a root config with the one line beside roles that name
// no unit. It fails a root without the line or with a unit beside it, and a role that names one.
func TestUnitsLineNamesALostLineOrAUnit(t *testing.T) {
	t.Parallel()
	const units, other, unit = "\"ws:units\" = \"in-sync\"\n", "\"apt:a\" = \"latest\"\n", "\"ws:file/a\" = \"in-sync\"\n"
	for name, tc := range map[string]struct {
		root, role string
		errs       int
	}{
		"the one line":            {root: units + other, role: other},
		"no line":                 {root: other, role: other, errs: 1},
		"a line of another value": {root: "\"ws:units\" = \"latest\"\n", role: other, errs: 1},
		"a unit in the root":      {root: units + unit, role: other, errs: 1},
		"a unit in a role":        {root: units, role: unit, errs: 1},
		"the line in a role":      {root: units, role: units, errs: 1},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			for f, lines := range map[string]string{"mise.side.toml": tc.root, "a.role": tc.role} {
				if err := os.WriteFile(filepath.Join(dir, f), []byte("[bootstrap.packages]\n"+lines), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			r := &recorder{TB: t}
			if UnitsLine(r, filepath.Join(dir, "mise.side.toml"), filepath.Join(dir, "*.role")); len(r.errs) != tc.errs {
				t.Errorf("errors = %v, want %d", r.errs, tc.errs)
			}
		})
	}
}

// TestFrameKeysNamesASharedKey fails a role's entry of a path that the frame declares, and passes
// two apart and a shared table that merges.
func TestFrameKeysNamesASharedKey(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write := func(name, text string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	packages := "[bootstrap.packages]\n\"apt:a\" = \"latest\"\n"
	frame := write("frame.toml", packages+"[bootstrap.files.\"/etc/x\"]\ncontent = \"x\"\n")
	write("apart.role", packages+"[bootstrap.files.\"/etc/y\"]\ncontent = \"y\"\n")
	r := &recorder{TB: t}
	if FrameKeys(r, []string{frame}, filepath.Join(dir, "*.role")); len(r.errs) != 0 {
		t.Errorf("a role apart from the frame: %v", r.errs)
	}
	write("shared.role", "[bootstrap.files.\"/etc/x\"]\ncontent = \"z\"\n")
	if FrameKeys(r, []string{frame}, filepath.Join(dir, "*.role")); len(r.errs) != 1 {
		t.Errorf("a role that shares /etc/x gives %v, want one error", r.errs)
	}
}
