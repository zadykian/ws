package sudo_test

import (
	"os"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/engine/core/resource/file"
	"github.com/zadykian/ws/engine/core/step"
	"github.com/zadykian/ws/macos/facts"
)

const sudoLocal = "/etc/pam.d/sudo_local"

// macUnits loads the role's units on a Mac of the user v.
func macUnits(t *testing.T, m *effecttest.Machine) []kind.Unit {
	fsys := fstest.MapFS{}
	for _, name := range []string{"units.toml.tmpl", "files/sudo_local"} {
		text, err := os.ReadFile(name) //nolint:gosec // a file of the role, named above
		if err != nil {
			t.Fatal(err)
		}
		fsys["sudo/"+name] = &fstest.MapFile{Data: text}
	}
	m.Results["id -u v"] = effecttest.Result{Out: []byte("501\n")}
	m.Results["id -g v"] = effecttest.Result{Out: []byte("20\n")}
	m.Results["dscl . -read /Users/v NFSHomeDirectory"] = effecttest.Result{Out: []byte("NFSHomeDirectory: /Users/v\n")}
	m.Dirs["/etc"], m.Dirs["/etc/pam.d"] = 0o755, 0o755
	units, err := kind.Load(kind.Env{M: m, Out: &effecttest.Out{}, System: kind.MacOS, User: "v",
		Data: facts.Mac{User: "v", Home: "/Users/v"}}, fsys)
	if err != nil {
		t.Fatal(err)
	}
	return units
}

func runUnits(t *testing.T, units []kind.Unit) {
	if _, err := step.Run(t.Context(), kind.Steps(units), &effecttest.Out{}, false); err != nil {
		t.Fatal(err)
	}
}

// The unit writes sudo_local whole, root's and readable by all: ws's header, then pam_tid's line.
// A second run plans nothing and asks no sudo.
func TestSudoUnitWritesTouchIDsLine(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	units := macUnits(t, m)
	if names := kind.Names(units); !slices.Equal(names, []string{"file/sudo-touch-id"}) {
		t.Fatalf("units = %q, want file/sudo-touch-id alone", names)
	}
	runUnits(t, units)
	lines := strings.Split(strings.TrimSuffix(string(m.Files[sudoLocal]), "\n"), "\n")
	if len(lines) != 2 || !file.Ours([]byte(lines[0])) || strings.Join(strings.Fields(lines[1]), " ") != "auth sufficient pam_tid.so" {
		t.Errorf("sudo_local = %q, want ws's header and pam_tid's line", lines)
	}
	if a, err := m.RootAttrs(sudoLocal); err != nil || a.Mode != 0o444 || a.UID != 0 || a.GID != 0 {
		t.Errorf("sudo_local attrs = %+v, %v; want root's at 0444", a, err)
	}
	if p, err := units[0].Step.Plan(t.Context()); err != nil || len(p.Changes) > 0 {
		t.Errorf("second plan = %v, %v; want none", p.Changes, err)
	}
	m.Calls = nil
	runUnits(t, units)
	if slices.ContainsFunc(m.Calls, func(c string) bool { return !strings.HasPrefix(c, "read ") && !strings.HasPrefix(c, "stat ") }) {
		t.Errorf("the second run called %q, want reads alone: no sudo and no write", m.Calls)
	}
}

// A file of a person's there is replaced, as ws owns sudo_local whole on a Mac reset to a clean
// macOS.
func TestSudoUnitReplacesAnotherFile(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Files[sudoLocal] = []byte("auth       sufficient     pam_reattach.so\n")
	runUnits(t, macUnits(t, m))
	if !file.Ours(m.Files[sudoLocal]) {
		t.Errorf("sudo_local = %q, want ws's", m.Files[sudoLocal])
	}
}
