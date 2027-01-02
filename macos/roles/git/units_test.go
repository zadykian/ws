package git_test

import (
	"testing"
	"testing/fstest"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/macos/facts"
	"github.com/zadykian/ws/macos/roles/git"
	"github.com/zadykian/ws/macos/roles/rolestest"
)

// misesGh is where mise installs the tree's gh.
const misesGh = "/Users/v/.local/share/mise/installs/gh/VERSION/gh_VERSION_macOS_arm64/bin/gh"

// ghChecks are the checks of the units that ask GitHub, which pass.
var ghChecks = []string{runPath + " " + rolestest.Self + " macos git login --check",
	runPath + " " + rolestest.Self + " macos git sign-key --check"}

// runPath is the env and PATH that a run state's lines start with.
const runPath = "env PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"

// macUnits loads the role's units on a Mac of the user v, whose ws is /ws, with git's texts. A
// stand-in holds state/ssh-cards, which ssh's role has and state/gh-login waits on.
func macUnits(t *testing.T, m *effecttest.Machine, texts git.Texts) []kind.Unit {
	units, _ := loadUnits(t, m, facts.Mac{User: "v", Home: "/Users/v", Git: texts})
	return units
}

// loadUnits loads the role's units on a Mac of the facts f, with mise's gh, and returns them
// with the lines that they print.
func loadUnits(t *testing.T, m *effecttest.Machine, f facts.Mac) ([]kind.Unit, *effecttest.Out) {
	f.ToolPath = func(string) string { return misesGh }
	m.Files[misesGh] = []byte("gh")
	for _, line := range ghChecks {
		m.Results[line] = effecttest.Result{}
	}
	m.Dirs["/Users/v"], m.Dirs["/etc"], m.Dirs["/"] = 0o750, 0o755, 0o755
	m.Owners["/Users/v"] = [2]int{501, 20}
	fsys := rolestest.Specs(t, "git/units.toml.tmpl", "git/files/gitconfig", "git/files/allowed_signers.tmpl",
		"git/files/agent-ssh-keygen.tmpl", "git/files/card-signing-key.tmpl")
	fsys["ssh/units.toml.tmpl"] = &fstest.MapFile{Data: []byte(
		"[state.ssh-cards.run]\nuser = \"v\"\ncreates = [\"/\"]\ncommand = [\"true\"]\n")}
	return rolestest.Units(t, m, f, fsys)
}

func TestGitsScriptsAreExecutable(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Results[rolestest.Self+" macos git included"] = effecttest.Result{}
	rolestest.Apply(t, macUnits(t, m, git.Texts{Keygen: "#!/bin/sh\nexec ssh-keygen \"$@\"\n",
		CardKey: "#!/bin/sh\nexit 1\n"})...)
	for _, script := range []string{"/etc/ws/agent-ssh-keygen", "/etc/ws/card-signing-key"} {
		if m.Modes[script]&0o777 != 0o755 {
			t.Errorf("the mode of %s = %v, want 0755", script, m.Modes[script])
		}
	}
}
