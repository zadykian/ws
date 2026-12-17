package fresh_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/engine/core/step"
	"github.com/zadykian/ws/ubuntu/roles/rolestest"
)

const (
	profilePath = "/etc/profile.d/ws-editor.sh"
	wrapperPath = "/usr/local/bin/fresh"
)

// hostUnits loads the role's units on the host's side, with fakePins as the role's mise.toml.
func hostUnits(t *testing.T) (*effecttest.Machine, []kind.Unit) {
	specs := hostSpecs(t)
	specs["fresh/mise.toml"] = &fstest.MapFile{Data: []byte(fakePins)}
	return rolestest.HostUnits(t, specs)
}

// hostSpecs reads the role's files that the host loads, its own mise.toml among them.
func hostSpecs(t *testing.T) fstest.MapFS {
	return rolestest.Specs(t, "fresh/units.toml.tmpl", "fresh/files/config.json.tmpl",
		"fresh/files/themes/jetbrains-dark.json", "fresh/files/fresh.tmpl", "fresh/files/ws-editor.sh", "fresh/mise.toml")
}

// The role's own mise.toml, the shared file, pins the Fresh that the wrapper names, on each side.
func TestTheRolesPinsNameFresh(t *testing.T) {
	t.Parallel()
	pins, err := os.ReadFile("mise.toml")
	if err != nil {
		t.Fatal(err)
	}
	_, gus := loadRole(t, pins)
	if err := runUnits(t, gus, "file/fresh-wrapper"); err != nil {
		t.Errorf("the guest's wrapper: %v", err)
	}
	_, hus := rolestest.HostUnits(t, hostSpecs(t))
	if _, err := step.Run(t.Context(), kind.Steps([]kind.Unit{rolestest.Unit(t, hus, "file/fresh-wrapper")}), &effecttest.Out{}, false); err != nil {
		t.Errorf("the host's wrapper: %v", err)
	}
}

// editors sources the profile in sh, with no editor in its environment, and returns EDITOR and
// VISUAL as it leaves them.
func editors(t *testing.T, profile []byte) string {
	path := filepath.Join(t.TempDir(), "ws-editor.sh")
	if err := os.WriteFile(path, profile, 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), "/bin/sh", "-c", `. "$1" && printf '%s %s' "$EDITOR" "$VISUAL"`, "sh", path) //nolint:gosec // sh sources the test's copy of the role's file
	cmd.Env = []string{"PATH=/usr/bin:/bin"}
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("sourcing the profile: %v", err)
	}
	return string(out)
}

// A login shell on either side edits by ws's wrapper. The profile names the wrapper's file for both
// variables, and the side writes the wrapper in /usr/local/bin. A second plan changes nothing.
func TestTheProfileNamesWsWrapper(t *testing.T) {
	t.Parallel()
	gm, gus := loadUnits(t)
	if err := runUnits(t, gus, "file/fresh-wrapper", "file/fresh-profile"); err != nil {
		t.Fatal(err)
	}
	hm, hus := hostUnits(t)
	if _, err := step.Run(t.Context(), kind.Steps(hus), &effecttest.Out{}, false); err != nil {
		t.Fatal(err)
	}
	name := filepath.Base(wrapperPath)
	for side, m := range map[string]*effecttest.Machine{"guest": gm, "host": hm} {
		if got := editors(t, m.Files[profilePath]); got != name+" "+name {
			t.Errorf("%s: EDITOR and VISUAL = %q, want %s for both", side, got, name)
		}
		if m.Modes[profilePath] != 0o644 {
			t.Errorf("%s: the profile's mode is %o, want 644", side, m.Modes[profilePath])
		}
		if string(m.Files[wrapperPath]) != string(wrapper) || m.Modes[wrapperPath] != 0o755 {
			t.Errorf("%s: %s is not the role's wrapper at 755", side, wrapperPath)
		}
	}
	for side, u := range map[string]kind.Unit{"guest": gus["file/fresh-profile"], "host": rolestest.Unit(t, hus, "file/fresh-profile")} {
		if p := rolestest.Plan(t, u); len(p.Changes) != 0 {
			t.Errorf("%s: second plan = %v; want none", side, p.Changes)
		}
	}
}
