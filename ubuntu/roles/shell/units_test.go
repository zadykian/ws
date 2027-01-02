package shell_test

import (
	"os"
	"slices"
	"testing"
	"testing/fstest"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/engine/core/step"
	"github.com/zadykian/ws/internal/shellcfg"
	"github.com/zadykian/ws/ubuntu/roles/rolestest"
	"github.com/zadykian/ws/ubuntu/values"
)

// fakePins is the role's mise.toml that the tests load: each tool at a version of its own.
const fakePins = "[tools]\n\"" + atuin + "\" = \"VERSION\"\n\"" + starship + "\" = \"VERSION\"\n"

// specs reads the shell's spec and the files its units write, its own mise.toml among them.
func specs(t *testing.T) fstest.MapFS {
	return rolestest.Specs(t, "shell/units.toml.tmpl", "shell/mise.toml", "shell/files/starship.toml", "shell/files/atuin.toml",
		"shell/files/zshrc", "shell/files/guest.zshrc.side", "shell/files/host.zshrc.side")
}

// pinned is specs with fakePins as the role's mise.toml.
func pinned(t *testing.T) fstest.MapFS {
	fsys := specs(t)
	fsys["shell/mise.toml"] = &fstest.MapFile{Data: []byte(fakePins)}
	return fsys
}

// sideUnits loads the shell's units on side, host or guest, with that side's default values, on a
// machine with root's home and /etc/ws.
func sideUnits(t *testing.T, side string) (*effecttest.Machine, []kind.Unit) {
	var data any = values.Default()
	if side == "host" {
		data = values.DefaultHost()
	}
	m := effecttest.NewMachine()
	m.Dirs["/root"], m.Dirs["/etc"], m.Dirs["/etc/ws"] = 0o700, 0o755, 0o755
	return m, rolestest.UnitsOn(t, m, kind.Env{Data: data, Side: side}, pinned(t))
}

// write runs the units as ws unit write does.
func write(t *testing.T, us ...kind.Unit) error {
	_, err := step.Run(t.Context(), kind.Steps(us), &effecttest.Out{}, false)
	return err
}

// The host takes the guest's zsh units, with its own side. A second plan finds nothing to do.
func TestTheHostTakesTheZshUnitsAlone(t *testing.T) {
	t.Parallel()
	m, us := sideUnits(t, "host")
	want := []string{"file/shell-atuin", "file/shell-atuin-config", "file/shell-profile-line", "file/shell-starship",
		"file/shell-starship-config", "file/shell-zprofile-line", "file/shell-zsh-side", "file/shell-zshenv-line",
		"file/shell-zshrc", "file/shell-zshrc-line", "state/shell-login"}
	if got := kind.Names(us); !slices.Equal(got, want) {
		t.Fatalf("the host's units = %q, want %q", got, want)
	}
	m.Results[asRoot+"sh -c getent passwd root | cut -d: -f7"] = effecttest.Result{Out: []byte("/usr/bin/zsh\n")}
	if err := write(t, us...); err != nil {
		t.Fatal(err)
	}
	side, err := os.ReadFile("files/host.zshrc.side")
	if err != nil {
		t.Fatal(err)
	}
	if got := m.Files[shellcfg.Side]; string(got) != string(side) {
		t.Errorf("%s = %q, want files/host.zshrc.side", shellcfg.Side, got)
	}
	for _, u := range us {
		if got := rolestest.Changes(t, u); got != nil {
			t.Errorf("second plan of %s = %q, want none", u.Name, got)
		}
	}
}
