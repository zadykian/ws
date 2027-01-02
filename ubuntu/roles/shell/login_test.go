package shell_test

import (
	"slices"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/ubuntu/roles/rolestest"
)

// asRoot is the line by which a run state calls a command as root, without the caller's session.
const asRoot = "env HOME=/root env -u XDG_RUNTIME_DIR -u DBUS_SESSION_BUS_ADDRESS " +
	"PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin "

// The role's units, in their order: the zsh files before the lines that name them.
func TestShellUnitsComeInOrder(t *testing.T) {
	t.Parallel()
	_, us := sideUnits(t, "guest")
	want := []string{"file/shell-atuin", "file/shell-atuin-config", "file/shell-profile-line",
		"file/shell-starship", "file/shell-starship-config", "file/shell-zprofile-line", "file/shell-zsh-side",
		"file/shell-zshenv-line", "file/shell-zshrc", "file/shell-zshrc-line", "state/shell-login"}
	if got := kind.Names(us); !slices.Equal(got, want) {
		t.Errorf("units = %q, want %q", got, want)
	}
}

// root's login shell turns to zsh where passwd names another, and stays where it names zsh.
func TestShellMakesZshRootsLoginShell(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		shell string
		want  []string
	}{
		{"/bin/bash\n", []string{"run chsh -s /usr/bin/zsh root as root"}},
		{"/usr/bin/zsh\n", nil},
	} {
		m, us := sideUnits(t, "guest")
		m.Results[asRoot+"sh -c getent passwd root | cut -d: -f7"] = effecttest.Result{Out: []byte(c.shell)}
		if got := rolestest.Changes(t, rolestest.Unit(t, us, "state/shell-login")); !slices.Equal(got, c.want) {
			t.Errorf("with %q in passwd: plan = %q, want %q", c.shell, got, c.want)
		}
	}
}
