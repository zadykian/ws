package devtools_test

import (
	"io/fs"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/engine/core/step"
	"github.com/zadykian/ws/ubuntu/roles/rolestest"
)

const systemPath = "PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"

// role is devtools' spec with its files and its mise files, as kind.Load finds a role's, with
// fakePins as its mise.toml.
func role(t *testing.T) fstest.MapFS {
	fsys := roleFiles(t)
	fsys["devtools/mise.toml"] = &fstest.MapFile{Data: []byte(fakePins)}
	return fsys
}

// roleFiles is role with the role's own mise.toml.
func roleFiles(t *testing.T) fstest.MapFS {
	return rolestest.Specs(t, "devtools/units.toml.tmpl", "devtools/mise.toml", "devtools/mise.guest.toml",
		"devtools/files/dotnet/sdks.toml", "devtools/files/gh-hosts.yml.tmpl", "devtools/files/install_location",
		"devtools/files/npm/package.json", "devtools/files/npm/package-lock.json")
}

// units loads devtools' units on a guest with root's home and /etc/ws.
func units(t *testing.T) (*effecttest.Machine, []kind.Unit) {
	m, us := rolestest.Units(t, role(t))
	m.Dirs["/root"], m.Dirs["/etc"], m.Dirs["/etc/ws"] = 0o700, 0o755, 0o755
	return m, us
}

// write runs the units as ws unit write does.
func write(t *testing.T, us ...kind.Unit) {
	if _, err := step.Run(t.Context(), kind.Steps(us), &effecttest.Out{}, false); err != nil {
		t.Fatal(err)
	}
}

// Each command runs as root in its home.
// roslyn's finds dotnet's tools first on its PATH, and npm's mise's Node.
func TestDevtoolsUnitsRunAsRoot(t *testing.T) {
	t.Parallel()
	m, us := units(t)
	names := kind.Names(us)
	for _, chain := range [][]string{
		{"file/devtools-npm-lock", "file/devtools-npm-package", "state/devtools-npm", "file/devtools-sql-formatter"},
		{"state/devtools-gh-telemetry", "state/devtools-gh-socket"},
	} {
		for i := 1; i < len(chain); i++ {
			if slices.Index(names, chain[i-1]) > slices.Index(names, chain[i]) {
				t.Errorf("order %q: %s runs before %s", names, chain[i], chain[i-1])
			}
		}
	}
	const as = "env HOME=/root env -u XDG_RUNTIME_DIR -u DBUS_SESSION_BUS_ADDRESS "
	tools := "PATH=/root/.dotnet/tools:" + strings.TrimPrefix(systemPath, "PATH=")
	node := "PATH=/root/.local/share/mise/installs/node/VERSION/bin:" + strings.TrimPrefix(systemPath, "PATH=")
	for name, path := range map[string]string{"state/devtools-npm": node, "state/devtools-gh-telemetry": systemPath,
		"state/devtools-gh-socket": systemPath, "state/devtools-roslyn": tools} {
		m.Calls = nil
		if got := rolestest.Changes(t, rolestest.Unit(t, us, name)); len(got) != 1 {
			t.Errorf("%s: plan = %q, want the command, as its check fails", name, got)
		}
		want := as + path + " sh -c"
		if !slices.ContainsFunc(m.Calls, func(c string) bool { return strings.Contains(c, want) }) {
			t.Errorf("%s: calls %q, want the check as %q", name, m.Calls, want)
		}
	}
}

// The npm files go in as root's, with the directories that a new home lacks.
func TestNpmFilesAreRootsWithTheirDirectories(t *testing.T) {
	t.Parallel()
	m, us := units(t)
	write(t, rolestest.Unit(t, us, "file/devtools-npm-lock"), rolestest.Unit(t, us, "file/devtools-npm-package"))
	dir := "/root/.local/lib/language-servers"
	for _, p := range []string{"/root/.local", "/root/.local/lib", dir} {
		if m.Dirs[p] != 0o755 || m.Owners[p] != [2]int{} {
			t.Errorf("%s: mode %o, owner %v; want 755, root's", p, m.Dirs[p], m.Owners[p])
		}
	}
	for _, name := range []string{"package.json", "package-lock.json"} {
		want, err := fs.ReadFile(os.DirFS("files/npm"), name)
		if err != nil {
			t.Fatal(err)
		}
		if p := dir + "/" + name; string(m.Files[p]) != string(want) || m.Owners[p] != [2]int{} {
			t.Errorf("%s: owner %v, or not files/npm's text", p, m.Owners[p])
		}
	}
}

func TestRustupCreatesItsBinaryOnce(t *testing.T) {
	t.Parallel()
	m, us := units(t)
	u := rolestest.Unit(t, us, "state/devtools-rustup")
	if got := rolestest.Changes(t, u); len(got) != 1 || !strings.Contains(got[0], "sh.rustup.rs") {
		t.Errorf("plan = %q, want the installer", got)
	}
	m.Files["/root/.cargo/bin/rustup"] = nil
	if got := rolestest.Changes(t, u); got != nil {
		t.Errorf("plan with rustup there = %q, want none", got)
	}
}
