package fresh_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/ubuntu/roles/rolestest"
)

const (
	profilePath = "/etc/profile.d/ws-editor.sh"
	wrapperPath = "/usr/local/bin/fresh"
)

// The role's own mise.toml, the shared file, pins the Fresh that the wrapper names, on each side.
func TestTheRolesPinsNameFresh(t *testing.T) {
	t.Parallel()
	_, gus := rolestest.Units(t, specs(t))
	_, hus := rolestest.HostUnits(t, specs(t))
	for side, us := range map[string][]kind.Unit{"guest": gus, "host": hus} {
		if err := runUnits(t, us, "file/fresh-wrapper"); err != nil {
			t.Errorf("the %s's wrapper: %v", side, err)
		}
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
	gm, gus := guestUnits(t)
	if err := runUnits(t, gus, "file/fresh-wrapper", "file/fresh-profile"); err != nil {
		t.Fatal(err)
	}
	hm, hus := rolestest.HostUnits(t, pinned(t))
	if err := runUnits(t, hus); err != nil {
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
	for side, us := range map[string][]kind.Unit{"guest": gus, "host": hus} {
		if got := rolestest.Changes(t, rolestest.Unit(t, us, "file/fresh-profile")); len(got) != 0 {
			t.Errorf("%s: second plan = %q, want none", side, got)
		}
	}
}
