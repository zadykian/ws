package fresh_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/macos/facts"
	"github.com/zadykian/ws/macos/roles/devtools"
	"github.com/zadykian/ws/macos/roles/rolestest"
)

const (
	// installs is where the user's mise puts the tree's tools.
	installs   = "/Users/v/.local/share/mise/installs/"
	configPath = "/Users/v/.config/fresh/config.json"
)

// which answers as the user's mise does for the tree's servers, and has no Fresh.
func which(name string) string {
	return map[string]string{
		"gopls":                    installs + "go-golang-org-x-tools-gopls/VERSION/bin/gopls",
		"postgres-language-server": installs + "github-supabase-community-postgres-language-server/VERSION/postgres-language-server",
		"docker-language-server":   installs + "github-docker-docker-language-server/VERSION/docker-language-server",
	}[name]
}

// all is the role's units in their order.
var all = []string{"file/fresh-editor", "file/fresh-wrapper", "file/fresh-config", "file/fresh-theme"}

// macUnits loads the role's units on a Mac of the user v.
func macUnits(t *testing.T, m *effecttest.Machine) []kind.Unit {
	m.Dirs["/Users/v"], m.Dirs["/usr/local"] = 0o750, 0o755
	m.Owners["/Users/v"] = [2]int{501, 20}
	units, _ := rolestest.Units(t, m, facts.Mac{User: "v", Home: "/Users/v", ToolPath: which,
		LSP: devtools.Servers("/Users/v", which)},
		rolestest.Specs(t, "fresh/units.toml.tmpl", "fresh/files/fresh", "fresh/files/config.json.tmpl",
			"fresh/files/themes/jetbrains-dark.json"))
	if got := kind.Names(units); !slices.Equal(slices.Sorted(slices.Values(got)), slices.Sorted(slices.Values(all))) {
		t.Fatalf("units = %v; want %v", got, all)
	}
	return units
}

// The wrapper runs the copy, so a run that makes no copy leaves no wrapper without its program.
func TestTheWrapperWaitsOnTheCopy(t *testing.T) {
	t.Parallel()
	us := macUnits(t, effecttest.NewMachine())
	if after := rolestest.Unit(t, us, "file/fresh-wrapper").Step.WaitsOn(); after != "file/fresh-editor" {
		t.Errorf("the wrapper waits on %q, want the copy", after)
	}
}

// The config names each server below the home, mise's installs included, as the user's facts give.
func TestTheMacsServersSitInTheHome(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	us := macUnits(t, m)
	rolestest.Apply(t, rolestest.Unit(t, us, "file/fresh-config"))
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
