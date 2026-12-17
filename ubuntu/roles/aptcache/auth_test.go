package aptcache

import (
	"errors"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/step"
)

// machine returns a machine whose package has made acng's group.
func machine() (*effecttest.Machine, *effecttest.Units) {
	m := effecttest.NewMachine()
	m.Results["getent group "+Group] = effecttest.Result{Out: []byte(Group + ":x:108:\n")}
	return m, &effecttest.Units{}
}

func run(t *testing.T, m *effecttest.Machine, u *effecttest.Units, check bool) (bool, string) {
	t.Helper()
	out := &effecttest.Out{}
	changed, err := step.Run(t.Context(), []step.Step{Password(m, u)}, out, check)
	if err != nil {
		t.Fatal(err)
	}
	return changed, strings.Join(out.Lines, "\n")
}

func TestPasswordIsDrawnOnceAndRestartsAcng(t *testing.T) {
	t.Parallel()
	m, u := machine()
	changed, shown := run(t, m, u, false)
	if !changed {
		t.Fatal("the first run changed nothing")
	}
	first := string(m.Files[AuthFile])
	if !regexp.MustCompile(`(?m)^AdminAuth: ws:[0-9a-f]{32}$`).MatchString(first) {
		t.Errorf("the file = %q, want AdminAuth: ws: and 32 hex characters", first)
	}
	if got := m.Owners[AuthFile]; got != [2]int{0, 108} || m.Modes[AuthFile] != 0o640 {
		t.Errorf("owner %v, mode %o; want 0:108, 640", got, m.Modes[AuthFile])
	}
	if want := []string{"restart " + Service}; !equal(u.Calls, want) {
		t.Errorf("unit calls = %q, want %q", u.Calls, want)
	}
	if pw := first[strings.Index(first, "ws:")+3 : len(first)-1]; strings.Contains(shown, pw) {
		t.Error("the plan's text shows the password")
	}
	if changed, _ := run(t, m, u, false); changed {
		t.Error("the second run changed something")
	}
	if string(m.Files[AuthFile]) != first || len(u.Calls) != 1 {
		t.Errorf("the second run replaced the password or restarted acng: %q", u.Calls)
	}
}

func TestPasswordKeepsAHeldFileAndFixesItsGroupAndMode(t *testing.T) {
	t.Parallel()
	m, u := machine()
	m.Files[AuthFile] = []byte("AdminAuth: ws:mine\n")
	m.Modes[AuthFile] = 0o644
	m.Owners[AuthFile] = [2]int{0, 0}
	if changed, _ := run(t, m, u, false); !changed {
		t.Fatal("a world-readable file changed nothing")
	}
	if got := string(m.Files[AuthFile]); got != "AdminAuth: ws:mine\n" {
		t.Errorf("the file = %q, want it kept", got)
	}
	if m.Modes[AuthFile] != 0o640 || m.Owners[AuthFile] != [2]int{0, 108} {
		t.Errorf("mode %o, owner %v; want 640, 0:108", m.Modes[AuthFile], m.Owners[AuthFile])
	}
	if want := []string{"restart " + Service}; !equal(u.Calls, want) {
		t.Errorf("unit calls = %q, want %q", u.Calls, want)
	}
}

func TestPasswordCheckChangesNothing(t *testing.T) {
	t.Parallel()
	m, u := machine()
	if changed, _ := run(t, m, u, true); !changed {
		t.Error("a missing file plans nothing")
	}
	if _, ok := m.Files[AuthFile]; ok || len(u.Calls) != 0 {
		t.Error("the check wrote the file or restarted acng")
	}
}

func TestPasswordNamesAMissingPackage(t *testing.T) {
	t.Parallel()
	m, u := effecttest.NewMachine(), &effecttest.Units{}
	m.Results["getent group "+Group] = effecttest.Result{Err: errors.New("exit status 2")}
	_, err := step.Run(t.Context(), []step.Step{Password(m, u)}, &effecttest.Out{}, false)
	if err == nil || !strings.Contains(err.Error(), "apt:apt-cacher-ng") {
		t.Errorf("err = %v, want it to name the package", err)
	}
}

func equal(a, b []string) bool { return slices.Equal(a, b) }
