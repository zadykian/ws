package fresh_test

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/macos/facts"
	"github.com/zadykian/ws/macos/roles/devtools"
)

const (
	// installs is where the user's mise puts the tree's tools.
	installs   = "/Users/v/.local/share/mise/installs/"
	misesFresh = installs + "github-sinelaw-fresh/VERSION/fresh"
	configPath = "/Users/v/.config/fresh/config.json"
)

// runs is the prefix of each line that a state unit runs, with the PATH it gives.
const runs = "env PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin sh -c "

// copyLines returns the lines of Fresh's copy in /usr/local/bin, with mise's path from. The check
// runs as the user, and the copy as root.
func copyLines(from string) (check, cp string) {
	const dst, tmp = "/usr/local/bin/fresh-editor", "/usr/local/bin/.fresh-editor.new"
	check = runs + "cmp -s \"$1\" " + dst + " && [ \"$(stat -f %u:%g:%Lp " + dst + ")\" = 0:0:755 ] sh " + from
	cp = runs + "test -x \"$1\" && mkdir -p /usr/local/bin && install -o root -g wheel -m 0755 \"$1\" " + tmp +
		" && mv -f " + tmp + " " + dst + " sh " + from
	return check, cp
}

// which answers as the user's mise does for the tree's servers.
func which(name string) string {
	return map[string]string{
		"gopls":                    installs + "go-golang-org-x-tools-gopls/VERSION/bin/gopls",
		"postgres-language-server": installs + "github-supabase-community-postgres-language-server/VERSION/postgres-language-server",
		"docker-language-server":   installs + "github-docker-docker-language-server/VERSION/docker-language-server",
	}[name]
}

// macUnits loads the role's units on a Mac of the user v, with mise's Fresh at from.
func macUnits(t *testing.T, m *effecttest.Machine, from string) map[string]kind.Unit {
	fsys := fstest.MapFS{}
	for _, name := range []string{"units.toml.tmpl", "files/fresh", "files/config.json.tmpl", "files/themes/jetbrains-dark.json"} {
		text, err := os.ReadFile(name) //nolint:gosec // a file of the role, named above
		if err != nil {
			t.Fatal(err)
		}
		fsys["fresh/"+name] = &fstest.MapFile{Data: text}
	}
	m.Results["id -u v"] = effecttest.Result{Out: []byte("501\n")}
	m.Results["id -g v"] = effecttest.Result{Out: []byte("20\n")}
	m.Results["dscl . -read /Users/v NFSHomeDirectory"] = effecttest.Result{Out: []byte("NFSHomeDirectory: /Users/v\n")}
	m.Dirs["/Users/v"], m.Dirs["/usr/local"] = 0o750, 0o755
	m.Owners["/Users/v"] = [2]int{501, 20}
	units, err := kind.Load(kind.Env{M: m, Out: &effecttest.Out{}, System: kind.MacOS, User: "v",
		Data: facts.Mac{User: "v", Home: "/Users/v", Fresh: facts.Fresh{From: from},
			LSP: devtools.Servers("/Users/v", which)}}, fsys)
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]kind.Unit{}
	for _, u := range units {
		byName[u.Name] = u
	}
	if got := kind.Names(units); len(got) != len(all) || len(byName) != len(all) {
		t.Fatalf("units = %v; want %v", got, all)
	}
	for _, name := range all {
		if byName[name].Name == "" {
			t.Fatalf("units = %v; want %v", kind.Names(units), all)
		}
	}
	return byName
}

// apply plans and applies each unit of the names, in order.
func apply(t *testing.T, us map[string]kind.Unit, names ...string) {
	for _, name := range names {
		p, err := us[name].Step.Plan(t.Context())
		if err == nil {
			err = us[name].Step.Apply(t.Context(), p)
		}
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
}

// all is the role's units in their order.
var all = []string{"state/fresh-editor", "file/fresh-wrapper", "file/fresh-config", "file/fresh-theme"}

// The copy runs through sudo where cmp fails, and a second plan changes nothing, with no sudo.
func TestFreshUnitsCopyMisesFreshAndWriteItsFiles(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	check, cp := copyLines(misesFresh)
	m.Results[check] = effecttest.Result{Err: effecttest.ExitError(1)}
	m.Results[cp] = effecttest.Result{}
	m.After = map[string]map[string]effecttest.Result{cp: {check: {}}}
	us := macUnits(t, m, misesFresh)
	apply(t, us, all...)
	if !slices.Contains(m.Calls, "run "+check) || !slices.Contains(m.Calls, "root "+cp) {
		t.Errorf("calls = %q, want the check as the user and the copy through sudo", m.Calls)
	}
	wrapper, err := os.ReadFile("files/fresh")
	if err != nil {
		t.Fatal(err)
	}
	if got := m.Files["/usr/local/bin/fresh"]; string(got) != string(wrapper) || m.Modes["/usr/local/bin/fresh"] != 0o755 {
		t.Errorf("wrapper %q at %o, want the role's file at 755", got, m.Modes["/usr/local/bin/fresh"])
	}
	for _, path := range []string{configPath, "/Users/v/.config/fresh/themes/jetbrains-dark.json"} {
		if owner := m.Owners[path]; owner != [2]int{501, 20} {
			t.Errorf("%s owner = %v, want the user's", path, owner)
		}
	}
	m.Calls = nil
	for _, name := range all {
		if p, err := us[name].Step.Plan(t.Context()); err != nil || len(p.Changes) > 0 {
			t.Errorf("%s: second plan = %v, %v; want none", name, p.Changes, err)
		}
	}
	for _, call := range m.Calls {
		if strings.HasPrefix(call, "root ") {
			t.Errorf("a plan with the copy in place ran %q, want no sudo", call)
		}
	}
}

// With no Fresh of mise's, the copy fails, and the wrapper waits on it.
func TestFreshCopyFailsWithNoMiseFresh(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	check, cp := copyLines("")
	m.Results[check] = effecttest.Result{Err: effecttest.ExitError(1)}
	m.Results[cp] = effecttest.Result{Err: effecttest.ExitError(1)}
	us := macUnits(t, m, "")
	u := us["state/fresh-editor"]
	p, err := u.Step.Plan(t.Context())
	if err == nil {
		err = u.Step.Apply(t.Context(), p)
	}
	if err == nil {
		t.Error("the copy with no Fresh of mise's passed")
	}
	if after := us["file/fresh-wrapper"].Step.WaitsOn(); after != "state/fresh-editor" {
		t.Errorf("the wrapper waits on %q, want the copy", after)
	}
}

// The config names each server below the home, mise's installs included, as the user's facts give.
func TestTheMacsServersSitInTheHome(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	us := macUnits(t, m, misesFresh)
	apply(t, us, "file/fresh-config")
	var lines []string
	for line := range strings.Lines(string(m.Files[configPath])) {
		if !strings.HasPrefix(strings.TrimSpace(line), "//") {
			lines = append(lines, line)
		}
	}
	var c struct {
		LSP map[string][]struct{ Command string } `json:"lsp"`
	}
	if err := json.Unmarshal([]byte(strings.Join(lines, "")), &c); err != nil {
		t.Fatal(err)
	}
	n := 0
	for language, list := range c.LSP {
		for _, s := range list {
			n++
			if !strings.HasPrefix(s.Command, "/Users/v/") {
				t.Errorf("%s: command %q, want it below the home", language, s.Command)
			}
		}
	}
	if n == 0 {
		t.Error("the config starts no server")
	}
}
