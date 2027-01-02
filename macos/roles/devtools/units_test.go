package devtools_test

import (
	"os"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/engine/core/step"
	"github.com/zadykian/ws/macos/facts"
)

// fakePins is the role's mise.toml that the tests load: the shared tools at a version of their own.
const fakePins = `[tools]
go = "VERSION"
"go:golang.org/x/tools/gopls" = "VERSION"
node = "VERSION"
"github:supabase-community/postgres-language-server" = "VERSION"
"github:docker/docker-language-server" = "VERSION"
`

// misesPinward is where mise installs the tree's pinward.
const misesPinward = "/Users/v/.local/share/mise/installs/github-zadykian-pinward/VERSION/pinward"

// macUnits loads the role's units as macRole does, with fakePins as the role's mise.toml.
func macUnits(t *testing.T, m *effecttest.Machine) []kind.Unit {
	return macRole(t, m, []byte(fakePins))
}

// macRole loads the role's units on a Mac of the user v, with mise's pinward and with pins as the
// role's mise.toml.
func macRole(t *testing.T, m *effecttest.Machine, pins []byte) []kind.Unit {
	fsys := fstest.MapFS{"devtools/mise.toml": &fstest.MapFile{Data: pins}}
	for _, name := range []string{"units.toml.tmpl", "mise.macos.toml", "files/gpg-agent.conf", "files/npm/package.json",
		"files/npm/package-lock.json", "files/paths", "files/scdaemon", "files/scdaemon.conf"} {
		text, err := os.ReadFile(name) //nolint:gosec // a file of the role, named above
		if err != nil {
			t.Fatal(err)
		}
		fsys["devtools/"+name] = &fstest.MapFile{Data: text}
	}
	m.Results["id -u v"] = effecttest.Result{Out: []byte("501\n")}
	m.Results["id -g v"] = effecttest.Result{Out: []byte("20\n")}
	m.Results["dscl . -read /Users/v NFSHomeDirectory"] = effecttest.Result{Out: []byte("NFSHomeDirectory: /Users/v\n")}
	m.Dirs["/Users/v"], m.Dirs["/usr/local"], m.Dirs["/etc/paths.d"] = 0o750, 0o755, 0o755
	m.Owners["/Users/v"] = [2]int{501, 20}
	m.Files[misesPinward] = []byte("pinward")
	units, err := kind.Load(kind.Env{M: m, Out: &effecttest.Out{}, System: kind.MacOS, User: "v",
		Data:       facts.Mac{User: "v", Home: "/Users/v", ToolPath: func(string) string { return misesPinward }},
		ToolsFiles: []string{"mise.toml", "mise.macos.toml"}}, fsys)
	if err != nil {
		t.Fatal(err)
	}
	return units
}

func TestPathNamesHomebrewsAndGosBin(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	statesRun(t, m)
	units := macUnits(t, m)
	if _, err := step.Run(t.Context(), kind.Steps(units), &effecttest.Out{}, false); err != nil {
		t.Fatal(err)
	}
	if got := string(m.Files["/etc/paths.d/ws"]); got != "/opt/homebrew/bin\n/usr/local/go/bin\n" || m.Owners["/etc/paths.d/ws"] != [2]int{} {
		t.Errorf("/etc/paths.d/ws = %q, owner %v; want both bins, root's", got, m.Owners["/etc/paths.d/ws"])
	}
}

func TestGoIsLinkedToMisesInstall(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	statesRun(t, m)
	units := macUnits(t, m)
	if _, err := step.Run(t.Context(), kind.Steps(units), &effecttest.Out{}, false); err != nil {
		t.Fatal(err)
	}
	want := "/Users/v/.local/share/mise/installs/go/VERSION"
	if got := m.Links["/usr/local/go"]; got != want {
		t.Errorf("/usr/local/go -> %q, want %q", got, want)
	}
	for _, u := range units {
		if p, err := u.Step.Plan(t.Context()); err != nil || len(p.Changes) > 0 {
			t.Errorf("%s: second plan = %v, %v; want none", u.Name, p.Changes, err)
		}
	}
}

// The role's own mise.toml, the shared file, pins the Go that the link names, so the role loads.
func TestTheRolesPinsNameGo(t *testing.T) {
	t.Parallel()
	pins, err := os.ReadFile("mise.toml")
	if err != nil {
		t.Fatal(err)
	}
	m := effecttest.NewMachine()
	statesRun(t, m)
	if _, err := step.Run(t.Context(), kind.Steps(macRole(t, m, pins)), &effecttest.Out{}, false); err != nil {
		t.Fatal(err)
	}
	if got := m.Links["/usr/local/go"]; !strings.HasPrefix(got, "/Users/v/.local/share/mise/installs/go/") {
		t.Errorf("/usr/local/go -> %q, want mise's Go", got)
	}
}
