package zsh_test

import (
	"os"
	"path"
	"regexp"
	"strings"
	"testing"

	"github.com/pelletier/go-toml/v2"
)

// spec is what the tests read of mise.macos.toml.
type spec struct {
	Bootstrap struct {
		Packages map[string]string            `toml:"packages"`
		Repos    map[string]map[string]string `toml:"repos"`
	} `toml:"bootstrap"`
	Dotfiles map[string]map[string]any `toml:"dotfiles"`
}

func readSpec(t *testing.T) spec {
	t.Helper()
	text, err := os.ReadFile("mise.macos.toml")
	if err != nil {
		t.Fatal(err)
	}
	var c spec
	if err := toml.Unmarshal(text, &c); err != nil {
		t.Fatal(err)
	}
	return c
}

// plugin matches a line of the zshrc that sources a plugin from where mise clones it.
var plugin = regexp.MustCompile(`(?m)^\s*source \$ws_plugins/([a-z-]+)/[a-z-]+\.zsh$`)

// commit is a clone's pin, a full commit.
var commit = regexp.MustCompile(`^[0-9a-f]{40}$`)

// mise clones each plugin that the zshrc sources at a full commit, where the zshrc looks for it,
// and no oh-my-zsh, whose git aliases went with it.
func TestMiseClonesThePluginsThatTheZshrcSources(t *testing.T) {
	t.Parallel()
	rc, err := os.ReadFile("files/zshrc")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(rc), "\nws_plugins=$HOME/.local/share/ws/zsh\n") {
		t.Fatal("files/zshrc's plugins are not those of ~/.local/share/ws/zsh")
	}
	want := map[string]bool{}
	for _, m := range plugin.FindAllStringSubmatch(string(rc), -1) {
		want["~/.local/share/ws/zsh/"+m[1]] = true
	}
	repos := readSpec(t).Bootstrap.Repos
	if len(want) != 2 || len(repos) != len(want) {
		t.Errorf("mise.macos.toml clones %d repositories, the zshrc sources %d plugins; want the two alone",
			len(repos), len(want))
	}
	for dir, repo := range repos {
		if !want[dir] || !commit.MatchString(repo["ref"]) {
			t.Errorf("mise.macos.toml clones %s at %q, want a plugin of the zshrc at a full commit", dir, repo["ref"])
		}
	}
}

// exports returns each NAME=VALUE that the side's export lines give, the last one of a name.
func exports(rc string) map[string]string {
	vars := map[string]string{}
	for line := range strings.Lines(rc) {
		rest, ok := strings.CutPrefix(line, "export ")
		if !ok {
			continue
		}
		for _, field := range strings.Fields(rest) {
			if name, value, ok := strings.Cut(field, "="); ok {
				vars[name] = value
			}
		}
	}
	return vars
}

// git, crontab -e and sudo find the editor by name on the PATH. So the name is that of the wrapper
// that the fresh role writes in /usr/local/bin, which every shell's PATH holds.
func TestZshSideNamesWsFreshTheEditor(t *testing.T) {
	t.Parallel()
	rc, err := os.ReadFile("files/zshrc.side")
	if err != nil {
		t.Fatal(err)
	}
	spec, err := os.ReadFile("../fresh/units.toml.tmpl")
	if err != nil {
		t.Fatal(err)
	}
	var units struct {
		File map[string]struct{ Path string } `toml:"file"`
	}
	if err := toml.Unmarshal(spec, &units); err != nil {
		t.Fatal(err)
	}
	wrapper := units.File["fresh-wrapper"].Path
	if wrapper != "/usr/local/bin/fresh" {
		t.Fatalf("the fresh role's wrapper is at %q, want /usr/local/bin/fresh", wrapper)
	}
	vars := exports(string(rc))
	for _, name := range []string{"EDITOR", "VISUAL"} {
		if vars[name] != path.Base(wrapper) {
			t.Errorf("files/zshrc.side exports %s=%q, want %s", name, vars[name], path.Base(wrapper))
		}
	}
}
