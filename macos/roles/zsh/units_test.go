package zsh_test

import (
	"os"
	"path"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/pelletier/go-toml/v2"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/engine/core/step"
	"github.com/zadykian/ws/internal/shellcfg"
	"github.com/zadykian/ws/macos/facts"
)

// misesStarship and misesAtuin are where mise installs the tree's starship and atuin.
const (
	misesStarship = "/Users/v/.local/share/mise/installs/github-starship-starship/VERSION/starship"
	misesAtuin    = "/Users/v/.local/share/mise/installs/github-atuinsh-atuin/VERSION/atuin"
)

// macUnits loads the role's units on a Mac of the user v, with mise's starship and atuin.
func macUnits(t *testing.T, m *effecttest.Machine) []kind.Unit {
	fsys := fstest.MapFS{}
	for _, name := range []string{"units.toml.tmpl", "files/zshrc", "files/starship.toml", "files/atuin.toml"} {
		text, err := os.ReadFile(name) //nolint:gosec // a file of the role, named above
		if err != nil {
			t.Fatal(err)
		}
		fsys["zsh/"+name] = &fstest.MapFile{Data: text}
	}
	m.Results["id -u v"] = effecttest.Result{Out: []byte("501\n")}
	m.Results["id -g v"] = effecttest.Result{Out: []byte("20\n")}
	m.Results["dscl . -read /Users/v NFSHomeDirectory"] = effecttest.Result{Out: []byte("NFSHomeDirectory: /Users/v\n")}
	m.Dirs["/Users/v"], m.Dirs["/etc"] = 0o750, 0o755
	m.Owners["/Users/v"] = [2]int{501, 20}
	units, err := kind.Load(kind.Env{M: m, Out: &effecttest.Out{}, Data: facts.Mac{User: "v", Home: "/Users/v",
		Zsh: facts.Zsh{StarshipFrom: misesStarship, AtuinFrom: misesAtuin}},
		System: kind.MacOS, User: "v"}, fsys)
	if err != nil {
		t.Fatal(err)
	}
	return units
}

func TestZshUnitsWriteTheHookThatZshrcSources(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	check, _ := starshipCopy()
	m.Results[check] = effecttest.Result{} // starship's copy is in place
	check, _ = atuinCopy()
	m.Results[check] = effecttest.Result{} // atuin's too
	units := macUnits(t, m)
	if _, err := step.Run(t.Context(), kind.Steps(units), &effecttest.Out{}, false); err != nil {
		t.Fatal(err)
	}
	hook, err := os.ReadFile("files/zshrc")
	if err != nil {
		t.Fatal(err)
	}
	if got := m.Files["/etc/ws/zshrc"]; string(got) != string(hook) {
		t.Errorf("/etc/ws/zshrc = %q, want files/zshrc", got)
	}
	for path, source := range map[string]string{shellcfg.Starship: "files/starship.toml", shellcfg.AtuinDir + "/config.toml": "files/atuin.toml"} {
		config, err := os.ReadFile(source) //nolint:gosec // a file of the role, named above
		if err != nil {
			t.Fatal(err)
		}
		if got := m.Files[path]; string(got) != string(config) {
			t.Errorf("%s = %q, want %s", path, got, source)
		}
	}
	for _, u := range units {
		if p, err := u.Step.Plan(t.Context()); err != nil || len(p.Changes) > 0 {
			t.Errorf("%s: second plan = %v, %v; want none", u.Name, p.Changes, err)
		}
	}
	spec, err := os.ReadFile("mise.macos.toml")
	if err != nil {
		t.Fatal(err)
	}
	var c struct {
		Dotfiles map[string]map[string]any `toml:"dotfiles"`
	}
	if err := toml.Unmarshal(spec, &c); err != nil {
		t.Fatal(err)
	}
	// The line that mise adds to ~/.zshrc sources the file that the unit writes.
	if got := c.Dotfiles["~/.zshrc/ws"]["line"]; got != "source /etc/ws/zshrc" {
		t.Errorf("mise.macos.toml's line of ~/.zshrc = %q, want the one that sources /etc/ws/zshrc", got)
	}
}

// pluginsLine is the line of files/zshrc that names oh-my-zsh's plugins.
var pluginsLine = regexp.MustCompile(`(?m)^\s*plugins=\((.*)\)$`)

func TestZshrcLoadsThePluginsThatMiseClones(t *testing.T) {
	t.Parallel()
	rc, err := os.ReadFile("files/zshrc")
	if err != nil {
		t.Fatal(err)
	}
	m := pluginsLine.FindSubmatch(rc)
	if m == nil {
		t.Fatal("files/zshrc has no plugins line")
	}
	plugins := strings.Fields(string(m[1]))
	if got := plugins[len(plugins)-1]; got != "zsh-syntax-highlighting" {
		t.Errorf("plugins = %q, want zsh-syntax-highlighting last", plugins)
	}
	if !strings.Contains(string(rc), "zstyle ':omz:update' mode disabled") {
		t.Error("files/zshrc leaves oh-my-zsh's update on, which would move the checkout off its pin")
	}
	spec, err := os.ReadFile("mise.macos.toml")
	if err != nil {
		t.Fatal(err)
	}
	// mise clones in the file's order, and refuses a directory with files in it.
	omz := strings.Index(string(spec), `"~/.oh-my-zsh" =`)
	for _, name := range plugins {
		if name == "git" {
			continue // oh-my-zsh's own
		}
		at := strings.Index(string(spec), `"~/.oh-my-zsh/custom/plugins/`+name+`" =`)
		if at < 0 || omz < 0 || at < omz {
			t.Errorf("mise.macos.toml does not clone %s after oh-my-zsh", name)
		}
	}
}

// runs is the prefix of each line that a state unit runs, with the PATH it gives.
const runs = "env PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin sh -c "

// toolCopy returns the lines that copy mise's program from into /usr/local/bin/name. The check runs
// as the user, and the copy as root.
func toolCopy(name, from string) (check, cp string) {
	dst, tmp := "/usr/local/bin/"+name, "/usr/local/bin/."+name+".new"
	check = runs + "cmp -s \"$1\" " + dst + " && [ \"$(stat -f %u:%g:%Lp " + dst + ")\" = 0:0:755 ] sh " + from
	cp = runs + "test -x \"$1\" && mkdir -p /usr/local/bin && install -o root -g wheel -m 0755 \"$1\" " + tmp +
		" && mv -f " + tmp + " " + dst + " sh " + from
	return check, cp
}

// atuinCopy is the lines of atuin's copy.
func atuinCopy() (check, cp string) { return toolCopy("atuin", misesAtuin) }

// fzf's zsh lines bind Ctrl+R unless FZF_CTRL_R_COMMAND is set and empty before them, and the key is
// atuin's. fzf lists by fd, as on a guest.
func TestZshrcClearsFzfsCtrlRBeforeItsLines(t *testing.T) {
	t.Parallel()
	text, err := os.ReadFile("files/zshrc")
	if err != nil {
		t.Fatal(err)
	}
	rc := string(text)
	for _, line := range []string{
		"export FZF_DEFAULT_COMMAND='fd --type f --hidden --exclude .git'\n",
		"export FZF_CTRL_T_COMMAND=$FZF_DEFAULT_COMMAND\n",
		"export FZF_ALT_C_COMMAND='fd --type d --hidden --exclude .git'\n",
		`eval "$(zoxide init zsh)"`,
	} {
		if !strings.Contains(rc, line) {
			t.Errorf("files/zshrc lacks %q", line)
		}
	}
	unbind := strings.Index(rc, "\nFZF_CTRL_R_COMMAND=\n")
	fzf := strings.Index(rc, "source <(fzf --zsh)")
	starship := strings.Index(rc, "starship init zsh")
	if unbind < 0 || fzf < 0 || unbind > fzf || fzf > starship {
		t.Errorf("files/zshrc: Ctrl+R's clear at %d, fzf's lines at %d, starship's init at %d; want that order",
			unbind, fzf, starship)
	}
	spec, err := os.ReadFile("mise.macos.toml")
	if err != nil {
		t.Fatal(err)
	}
	var c struct {
		Bootstrap struct {
			Packages map[string]string `toml:"packages"`
		} `toml:"bootstrap"`
	}
	if err := toml.Unmarshal(spec, &c); err != nil {
		t.Fatal(err)
	}
	for _, formula := range []string{"brew:fzf", "brew:zoxide"} {
		if c.Bootstrap.Packages[formula] != "latest" {
			t.Errorf("mise.macos.toml lacks %s", formula)
		}
	}
}

// exports returns each NAME=VALUE that the zshrc's export lines give, the last one of a name.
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
func TestZshrcNamesWsFreshTheEditor(t *testing.T) {
	t.Parallel()
	rc, err := os.ReadFile("files/zshrc")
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
			t.Errorf("files/zshrc exports %s=%q, want %s", name, vars[name], path.Base(wrapper))
		}
	}
}
