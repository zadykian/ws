package git_test

import (
	"errors"
	"os/exec"
	"strconv"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/engine/core/step"
	"github.com/zadykian/ws/ubuntu/roles/rolestest"
	"github.com/zadykian/ws/ubuntu/values"
)

const (
	check    = rolestest.Self + " ubuntu guest git check"
	included = rolestest.Self + " ubuntu guest git included"
	include  = "[include]\n\tpath = /etc/ws/gitconfig\n"
	pub      = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIGit ws@box\n"
)

// units loads git's units on a guest whose own values are in yml, with root's home and /etc/ws. The
// guest's check of its git passes.
func units(t *testing.T, yml string) (*effecttest.Machine, []kind.Unit) {
	v, err := values.Parse([]byte(yml))
	if err != nil {
		t.Fatal(err)
	}
	m := effecttest.NewMachine()
	m.Dirs["/root"], m.Dirs["/etc"], m.Dirs["/etc/ws"] = 0o700, 0o755, 0o755
	m.Results[check] = effecttest.Result{}
	return m, rolestest.UnitsOn(t, m, kind.Env{Data: v}, rolestest.Specs(t, "git/units.toml.tmpl",
		"git/files/ws.gitconfig.tmpl", "git/files/allowed_signers.tmpl", "git/files/agent-ssh-keygen"))
}

// write runs the units as ws unit write does.
func write(t *testing.T, us ...kind.Unit) error {
	_, err := step.Run(t.Context(), kind.Steps(us), &effecttest.Out{}, false)
	return err
}

// gitConfig is the git config that the role writes on a guest whose own values are in yml.
func gitConfig(t *testing.T, yml string) []byte {
	m, us := units(t, yml)
	if err := write(t, rolestest.Unit(t, us, "file/git-config")); err != nil {
		t.Fatal(err)
	}
	return m.Files["/etc/ws/gitconfig"]
}

// exits is the error of a command that exits with code, saying why on its standard error.
func exits(t *testing.T, code int, why string) error {
	_, err := exec.Command("sh", "-c", `echo "$1" >&2; exit "$2"`, "sh", why, strconv.Itoa(code)).Output() //nolint:gosec // G204: the test's own sh, its words as arguments
	var exit *exec.ExitError
	if !errors.As(err, &exit) {
		t.Fatalf("sh: %v, want an exit status", err)
	}
	return err
}
