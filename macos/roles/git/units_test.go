package git_test

import (
	"os"
	"os/exec"
	"slices"
	"testing"
	"testing/fstest"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/macos/facts"
	"github.com/zadykian/ws/macos/roles/git"
)

// misesGh is where mise installs the tree's gh.
const misesGh = "/Users/v/.local/share/mise/installs/gh/VERSION/gh_VERSION_macOS_arm64/bin/gh"

// The run state's lines of gh: its check, which runs as the user, and its command, which runs as
// root.
const (
	ghCheck = "env PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin sh -c cmp -s \"$1\" " +
		"/usr/local/bin/gh && [ \"$(stat -f %u:%g:%Lp /usr/local/bin/gh)\" = 0:0:755 ] sh " + misesGh
	ghCopy = "env PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin sh -c test -x \"$1\" && " +
		"mkdir -p /usr/local/bin && install -o root -g wheel -m 0755 \"$1\" /usr/local/bin/.gh.new && " +
		"mv -f /usr/local/bin/.gh.new /usr/local/bin/gh sh " + misesGh
)

// ghChecks are the checks of the units that ask GitHub, which pass unless a test sets them.
var ghChecks = []string{runPath + " /ws macos git login --check", runPath + " /ws macos git auth-key --check",
	runPath + " /ws macos git sign-key --check"}

// runPath is the env and PATH that a run state's lines start with.
const runPath = "env PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"

// macUnits loads the role's units on a Mac of the user v, whose ws is /ws, with git's texts. A
// stand-in holds state/ssh-sign-key, which ssh's role has and state/gh-login waits on.
func macUnits(t *testing.T, m *effecttest.Machine, texts git.Texts) []kind.Unit {
	return loadUnits(t, m, facts.Mac{User: "v", Home: "/Users/v", Git: facts.Git{Texts: texts, GhFrom: misesGh}},
		&effecttest.Out{})
}

// loadUnits loads the role's units on a Mac of the facts f, whose lines go to out.
func loadUnits(t *testing.T, m *effecttest.Machine, f facts.Mac, out *effecttest.Out) []kind.Unit {
	for _, line := range ghChecks {
		if _, ok := m.Results[line]; !ok {
			m.Results[line] = effecttest.Result{}
		}
	}
	fsys := fstest.MapFS{"ssh/units.toml.tmpl": &fstest.MapFile{Data: []byte(
		"[state.ssh-sign-key.run]\nuser = \"v\"\ncreates = [\"/\"]\ncommand = [\"true\"]\n")}}
	for _, name := range []string{"units.toml.tmpl", "files/gitconfig.tmpl", "files/allowed_signers.tmpl",
		"files/agent-ssh-keygen.tmpl", "files/card-signing-key.tmpl"} {
		text, err := os.ReadFile(name) //nolint:gosec // a file of the role, named above
		if err != nil {
			t.Fatal(err)
		}
		fsys["git/"+name] = &fstest.MapFile{Data: text}
	}
	m.Results["id -u v"] = effecttest.Result{Out: []byte("501\n")}
	m.Results["id -g v"] = effecttest.Result{Out: []byte("20\n")}
	m.Results["dscl . -read /Users/v NFSHomeDirectory"] = effecttest.Result{Out: []byte("NFSHomeDirectory: /Users/v\n")}
	m.Dirs["/Users/v"], m.Dirs["/etc"], m.Dirs["/"] = 0o750, 0o755, 0o755
	m.Owners["/Users/v"] = [2]int{501, 20}
	units, err := kind.Load(kind.Env{M: m, Out: out, Self: "/ws", System: kind.MacOS, User: "v",
		Data: f}, fsys)
	if err != nil {
		t.Fatal(err)
	}
	return units
}

// apply plans and applies each unit once, as the fake's has answers alike whatever the file holds.
func apply(t *testing.T, units []kind.Unit) {
	for _, u := range units {
		p, err := u.Step.Plan(t.Context())
		if err == nil {
			err = u.Step.Apply(t.Context(), p)
		}
		if err != nil {
			t.Fatalf("%s: %v", u.Name, err)
		}
	}
}

func exitOne() error {
	return exec.Command("sh", "-c", "exit 1").Run()
}

func TestGitUnitsWriteTheFilesAndTheInclude(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Results["/ws macos git included"] = effecttest.Result{Err: exitOne()}
	m.Results[ghCheck] = effecttest.Result{}
	texts := git.Texts{Config: "[user]\n\tname = me\n", Keygen: "#!/bin/sh\nexec ssh-keygen \"$@\"\n",
		CardKey: "#!/bin/sh\necho key::ssh-ed25519 AAAA\n", Signers: "me@zadykian.dev ssh-ed25519 AAAA nano\n"}
	units := macUnits(t, m, texts)
	apply(t, units)
	for path, want := range map[string]string{"/etc/ws/gitconfig": texts.Config, "/etc/ws/allowed_signers": texts.Signers,
		"/etc/ws/agent-ssh-keygen": texts.Keygen, "/etc/ws/card-signing-key": texts.CardKey, "/Users/v/.gitconfig": "[include]\n\tpath = /etc/ws/gitconfig\n"} {
		if got := string(m.Files[path]); got != want {
			t.Errorf("%s = %q, want %q", path, got, want)
		}
	}
	m.Results["/ws macos git included"] = effecttest.Result{}
	for _, u := range units {
		if p, err := u.Step.Plan(t.Context()); err != nil || len(p.Changes) > 0 {
			t.Errorf("%s: second plan = %v, %v; want none", u.Name, p.Changes, err)
		}
	}
}

func TestGitsScriptsAreExecutable(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Results["/ws macos git included"] = effecttest.Result{}
	m.Results[ghCheck] = effecttest.Result{}
	apply(t, macUnits(t, m, git.Texts{Config: "[gpg]\n", Keygen: "#!/bin/sh\nexec ssh-keygen \"$@\"\n",
		CardKey: "#!/bin/sh\nexit 1\n"}))
	for _, script := range []string{"/etc/ws/agent-ssh-keygen", "/etc/ws/card-signing-key"} {
		if m.Modes[script]&0o777 != 0o755 {
			t.Errorf("the mode of %s = %v, want 0755", script, m.Modes[script])
		}
	}
}

func TestGhUnitCopiesMisesGh(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Results["/ws macos git included"] = effecttest.Result{}
	m.Results[ghCheck] = effecttest.Result{Err: exitOne()}
	m.Results[ghCopy] = effecttest.Result{}
	apply(t, macUnits(t, m, git.Texts{Config: "[gpg]\n"}))
	if !slices.Contains(m.Calls, "run "+ghCheck) || !slices.Contains(m.Calls, "root "+ghCopy) {
		t.Errorf("calls = %q, want the check as the user and the copy through sudo", m.Calls)
	}
}
