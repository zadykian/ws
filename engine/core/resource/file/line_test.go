package file_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/effect/local"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/engine/core/resource/file"
	"github.com/zadykian/ws/engine/core/step"
)

func TestLine(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct{ name, before, match, want string }{
		{"missing file", "", "", "PermitRootLogin no\n"},
		{"appended", "a\nb", "", "a\nb\nPermitRootLogin no\n"},
		{"present", "a\nPermitRootLogin no\nb\n", "", "a\nPermitRootLogin no\nb\n"},
		{"replaced", "a\n#PermitRootLogin yes\nb\n", `^#?PermitRootLogin\b`, "a\nPermitRootLogin no\nb\n"},
		{"no match", "a\n", `^#?PermitRootLogin\b`, "a\nPermitRootLogin no\n"},
	} {
		m := effecttest.NewMachine()
		if tt.before != "" {
			m.Files["/f"] = []byte(tt.before)
		}
		l := file.Line{M: m, Path: "/f", Text: "PermitRootLogin no", Match: tt.match, Mode: 0o644}
		applyAll(t, l)
		if got := string(m.Files["/f"]); got != tt.want {
			t.Errorf("%s: file = %q, want %q", tt.name, got, tt.want)
		}
		if again := applyAll(t, l); again != nil {
			t.Errorf("%s: second plan = %q, want none", tt.name, again)
		}
	}
}

func TestTwoLinesOfOneFileKeepEachOther(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Files["/f"] = []byte("a\n")
	one := file.Line{M: m, Path: "/f", Text: "one", Mode: 0o644}
	two := file.Line{M: m, Path: "/f", Text: "two", Mode: 0o644}
	g := resource.Group{Title: "F", Parts: []resource.Resource{one, two}}
	if _, err := step.Run(t.Context(), []step.Step{g}, &effecttest.Out{}, false); err != nil {
		t.Fatal(err)
	}
	if got := string(m.Files["/f"]); got != "a\none\ntwo\n" {
		t.Errorf("file = %q, want both lines", got)
	}
}

// linkedLine is a machine whose /f is a link to /srv/target, which holds the text, and the Line that
// removes "swap" from it. The link's own mode is 0777, and its owner the user 1000.
func linkedLine(text string) (*effecttest.Machine, file.Line) {
	m := effecttest.NewMachine()
	m.Files["/f"], m.Files["/srv/target"] = []byte(text), []byte(text)
	m.Links["/f"] = "/srv/target"
	m.Root["/f"] = effect.Attrs{UID: 1000, GID: 1000, Mode: 0o777}
	return m, file.Line{M: m, Path: "/f", Text: "swap", Absent: true}
}

func TestLineAbsentTakesTheModeAndOwnerOfALinksTarget(t *testing.T) {
	t.Parallel()
	for _, want := range []effect.Attrs{{Mode: 0o644}, {Mode: 0o600}, {UID: 1001, GID: 1002, Mode: 0o640}} {
		m, l := linkedLine("a\nswap\n")
		m.Modes["/srv/target"] = want.Mode
		m.Owners["/srv/target"] = [2]int{want.UID, want.GID}
		applyAll(t, l)
		got := effect.Attrs{UID: m.Owners["/f"][0], GID: m.Owners["/f"][1], Mode: m.Modes["/f"]}
		if text := string(m.Files["/f"]); text != "a\n" || got != want {
			t.Errorf("file = %q with %+v, want the line gone and the target's %+v", text, got, want)
		}
	}
}

func TestLineAbsentLeavesALinkWithoutTheLine(t *testing.T) {
	t.Parallel()
	_, l := linkedLine("a\n")
	if got := applyAll(t, l); got != nil {
		t.Errorf("plan = %q, want none: the link's own mode and owner are not the target's", got)
	}
}

func TestLineAbsentRefusesALinkToAFileOfModeZero(t *testing.T) {
	t.Parallel()
	m, l := linkedLine("a\nswap\n")
	m.Modes["/srv/target"] = 0
	cs, err := l.Plan(t.Context())
	if err == nil || !strings.Contains(err.Error(), "/f is a link to /srv/target, whose mode is 0") {
		t.Errorf("plan = %v, %v; want it to fail by the path, its target and the mode", cs, err)
	}
}

func TestLineAbsentPutsAFileOverALinkAndKeepsItsTarget(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	target, link := filepath.Join(dir, "target"), filepath.Join(dir, "link")
	if err := os.WriteFile(target, []byte("a\nswap\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	l := file.Line{M: local.OSMachine{Sudo: []string{}}, Path: link, Text: "swap", Absent: true}
	applyAll(t, l)
	for path, want := range map[string]string{link: "a\n", target: "a\nswap\n"} {
		fi, err := os.Lstat(path)
		if err != nil {
			t.Fatal(err)
		}
		text, err := os.ReadFile(path) //nolint:gosec // the path is the test's own
		if err != nil || string(text) != want || fi.Mode() != fs.FileMode(0o600) {
			t.Errorf("%s = %q of %s, %v; want %q in a regular file of 0600", filepath.Base(path), text, fi.Mode(), err, want)
		}
	}
	if again := applyAll(t, l); again != nil {
		t.Errorf("second plan = %q, want none", again)
	}
}
