package fresh_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/pelletier/go-toml/v2"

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

// copyRuns says whether the spec's command of Fresh's copy exits 0 with mise's Fresh at from. Its
// programs that write to /usr/local/bin are stood in for.
func copyRuns(t *testing.T, from string) bool {
	text, err := os.ReadFile("units.toml.tmpl")
	if err != nil {
		t.Fatal(err)
	}
	var spec struct {
		State map[string]struct {
			Run struct{ Command []string }
		}
	}
	if err := toml.Unmarshal(text, &spec); err != nil {
		t.Fatal(err)
	}
	command := spec.State["fresh-editor"].Run.Command
	if len(command) == 0 {
		t.Fatal("units.toml.tmpl holds no command of state/fresh-editor")
	}
	for i, arg := range command {
		command[i] = strings.ReplaceAll(arg, "{{ .Fresh.From }}", from)
	}
	dir := t.TempDir()
	for _, name := range []string{"install", "mkdir", "mv"} {
		effecttest.WriteProgram(t, dir+"/"+name, "#!/bin/sh\n")
	}
	cmd := exec.CommandContext(t.Context(), command[0], command[1:]...) //nolint:gosec // the unit's own command, run on stand-ins
	cmd.Env = []string{"PATH=" + dir}
	return cmd.Run() == nil
}

// With no Fresh of mise's, the copy fails, and the wrapper waits on it.
func TestFreshCopyFailsWithNoMiseFresh(t *testing.T) {
	t.Parallel()
	mises := t.TempDir() + "/fresh"
	effecttest.WriteProgram(t, mises, "#!/bin/sh\n")
	if !copyRuns(t, mises) {
		t.Error("the copy with a Fresh of mise's failed")
	}
	if copyRuns(t, "") {
		t.Error("the copy with no Fresh of mise's passed")
	}
	us := macUnits(t, effecttest.NewMachine(), "")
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
