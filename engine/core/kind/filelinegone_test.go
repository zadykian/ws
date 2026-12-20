package kind

import (
	"strings"
	"testing"
)

// goneSpec is an absent line unit for u's ~/.bashrc, with the extra fields.
func goneSpec(extra string) string { return lineSpec("absent = true\n" + extra) }

// The line goes out with the blank line that a line at the top put after it, and the old file is
// kept. A second plan finds nothing to do.
func TestAbsentLineGoesOutAndKeepsACopy(t *testing.T) {
	t.Parallel()
	e, m, _, _ := testEnv()
	withAccount(m)
	m.Files["/home/u/.bashrc"], m.Owners["/home/u/.bashrc"] = []byte(" . /etc/x\n\nmine\n"), [2]int{1001, 1001}
	units := loadOne(t, e, goneSpec(""), nil)
	if err := run(t, e, units); err != nil {
		t.Fatal(err)
	}
	if got := string(m.Files["/home/u/.bashrc"]); got != "mine\n" {
		t.Errorf("file = %q, want the line and its blank line out", got)
	}
	if kept := copies(m); len(kept) != 1 || string(m.Files[kept[0]]) != " . /etc/x\n\nmine\n" {
		t.Errorf("copies = %q, want the old file once", kept)
	}
	if m.Owners["/home/u/.bashrc"] != [2]int{1001, 1001} {
		t.Errorf("owner = %v, want u's kept", m.Owners["/home/u/.bashrc"])
	}
	if got := headlines(t, units[0].Step); got != nil {
		t.Errorf("second plan = %q, want none", got)
	}
}

// Below the top, the line goes alone, and the blank lines of the owner's text stay.
func TestAbsentLineKeepsTheOwnersBlankLines(t *testing.T) {
	t.Parallel()
	e, m, _, _ := testEnv()
	withAccount(m)
	m.Files["/home/u/.bashrc"] = []byte("a\n. /etc/x\n\nb\n")
	if err := run(t, e, loadOne(t, e, goneSpec(""), nil)); err != nil {
		t.Fatal(err)
	}
	if got := string(m.Files["/home/u/.bashrc"]); got != "a\n\nb\n" {
		t.Errorf("file = %q, want the line alone out", got)
	}
}

// A file that lacks the line, and a missing one, plan nothing.
func TestAbsentLineMissingPlansNothing(t *testing.T) {
	t.Parallel()
	e, m, _, _ := testEnv()
	withAccount(m)
	units := loadOne(t, e, goneSpec(""), nil)
	if got := headlines(t, units[0].Step); got != nil {
		t.Errorf("plan of a missing file = %q, want none", got)
	}
	m.Files["/home/u/.bashrc"] = []byte("mine\n")
	if got := headlines(t, units[0].Step); got != nil {
		t.Errorf("plan of a file that lacks the line = %q, want none", got)
	}
}

// Root reads through no link at the file, so it cannot tell whether the target holds the line.
func TestAbsentLineRefusesALink(t *testing.T) {
	t.Parallel()
	e, m, _, _ := testEnv()
	withAccount(m)
	m.Links["/home/u/.bashrc"] = "/etc/hostname"
	_, err := loadOne(t, e, goneSpec(""), nil)[0].Step.Plan(t.Context())
	if err == nil || !strings.Contains(err.Error(), "is a link to /etc/hostname: take '. /etc/x' out of that file") {
		t.Errorf("plan = %v, want the link refused with the remedy", err)
	}
}

func TestAbsentLineRefusesTheFieldsItCannotTake(t *testing.T) {
	t.Parallel()
	e, _, _, _ := testEnv()
	for _, extra := range []string{"mode = 0o600\n", "line_at = \"end\"\n", "check = [\"x\"]\n", "has = [\"x\"]\n"} {
		_, err := Load(e, tree(map[string]string{"r/units.toml.tmpl": goneSpec(extra)}))
		if err == nil || !strings.Contains(err.Error(), "an absent line takes owner, after and when alone") {
			t.Errorf("load with %q = %v, want it refused", extra, err)
		}
	}
	const several = "[file.l]\npath = \"/home/u/.bashrc\"\nowner = \"u\"\nline = \"a\\nb\\n\"\nabsent = true\n"
	if _, err := Load(e, tree(map[string]string{"r/units.toml.tmpl": several})); err == nil ||
		!strings.Contains(err.Error(), "an absent line is one line") {
		t.Errorf("load of several lines = %v, want it refused", err)
	}
}
