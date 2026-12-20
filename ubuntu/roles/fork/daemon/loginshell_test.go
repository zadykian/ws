package daemon

import (
	"os"
	"path"
	"testing"

	"github.com/pelletier/go-toml/v2"
)

// An exec that names no command opens the login shell that the shell role gives root, which a
// fork takes from its guest.
func TestLoginShellIsTheShellRoles(t *testing.T) {
	t.Parallel()
	text, err := os.ReadFile("../../shell/units.toml.tmpl")
	if err != nil {
		t.Fatal(err)
	}
	var spec struct {
		State map[string]struct {
			Run struct {
				Prints string `toml:"prints"`
			} `toml:"run"`
		} `toml:"state"`
	}
	if err := toml.Unmarshal(text, &spec); err != nil {
		t.Fatal(err)
	}
	shell := spec.State["shell-login"].Run.Prints
	if shell == "" || len(loginShell) != 2 || loginShell[0] != path.Base(shell) || loginShell[1] != "-l" {
		t.Errorf("loginShell = %q, want the shell role's %q as a login shell", loginShell, shell)
	}
}
