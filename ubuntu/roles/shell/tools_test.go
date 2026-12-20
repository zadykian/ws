package shell_test

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/pelletier/go-toml/v2"

	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/internal/shellcfg"
	"github.com/zadykian/ws/ubuntu/handles"
)

// miseConfig is what the tests read of a role's mise file.
type miseConfig struct {
	Tools     map[string]string `toml:"tools"`
	Bootstrap struct {
		Packages map[string]string            `toml:"packages"`
		Repos    map[string]map[string]string `toml:"repos"`
	} `toml:"bootstrap"`
}

// unitsFile is what the tests read of units.toml.tmpl, which reads as TOML before a render.
type unitsFile struct {
	File map[string]struct {
		Path   string `toml:"path"`
		Link   string `toml:"link"`
		Source string `toml:"source"`
	} `toml:"file"`
}

func readTOML(t *testing.T, name string, v any) {
	t.Helper()
	text, err := os.ReadFile(name) //nolint:gosec // a file of the role, named by the test
	if err != nil {
		t.Fatal(err)
	}
	if err := toml.Unmarshal(text, v); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
}

// starship and atuin are the tools' names in [tools], and their programs' directory in mise's
// installs.
const (
	starship = "github:starship/starship"
	atuin    = "github:atuinsh/atuin"
	installs = "/root/.local/share/mise/installs/"
)

// Each link names the program that mise installed at the role's pin, as mise names its directory,
// and each side's env file lists both units and their configs.
func TestShellLinksNameThePinnedPrograms(t *testing.T) {
	t.Parallel()
	m, e := machine(t)
	if err := write(t, e, units(t, e, "file/shell-starship", "file/shell-atuin")); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]string{
		"/usr/local/bin/starship": installs + "github-starship-starship/VERSION/starship",
		"/usr/local/bin/atuin":    installs + "github-atuinsh-atuin/VERSION/atuin",
	} {
		if got := m.Links[path]; got != want {
			t.Errorf("%s links to %q, want %q", path, got, want)
		}
	}
	for _, file := range []string{"mise.guest.toml", "mise.host.toml"} {
		var c miseConfig
		readTOML(t, file, &c)
		for _, unit := range []string{"shell-starship", "shell-starship-config", "shell-atuin", "shell-atuin-config"} {
			if c.Bootstrap.Packages["ws:file/"+unit] != "in-sync" {
				t.Errorf("%s lacks ws:file/%s", file, unit)
			}
		}
	}
}

// The role's own mise.toml, the shared file, pins both tools that the links name.
func TestTheRolesPinsNameBothTools(t *testing.T) {
	t.Parallel()
	pins, err := os.ReadFile("mise.toml")
	if err != nil {
		t.Fatal(err)
	}
	fsys := role(t)
	fsys["shell/mise.toml"].Data = pins
	_, e := machine(t)
	if _, err := kind.Load(e, fsys); err != nil {
		t.Error(err)
	}
}

// Each unit writes its config where the zshrc's variable names it, the Mac's path too, and the
// zshrc runs each program where its link puts it. The guest alone keeps atuin's database on the
// volume that the guest and its forks share, which its side names: the host's side exports none.
func TestShellConfigsAreShellcfgs(t *testing.T) {
	t.Parallel()
	var u unitsFile
	readTOML(t, "units.toml.tmpl", &u)
	rc, err := os.ReadFile("files/zshrc")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ unit, path, shared, line string }{
		{"shell-starship", shellcfg.Starship, "starship.toml", "export STARSHIP_CONFIG=" + shellcfg.Starship},
		{"shell-atuin", shellcfg.AtuinDir + "/config.toml", "atuin.toml", "export ATUIN_CONFIG_DIR=" + shellcfg.AtuinDir},
	} {
		config := u.File[c.unit+"-config"]
		if config.Path != c.path {
			t.Errorf("%s-config writes %q, want %q", c.unit, config.Path, c.path)
		}
		for _, line := range []string{c.line, `eval "$(` + u.File[c.unit].Path + ` init zsh)"`} {
			if !strings.Contains(string(rc), line) {
				t.Errorf("files/zshrc lacks %q", line)
			}
		}
		shared, err := os.ReadFile("../../../internal/shellcfg/" + c.shared)
		if err != nil {
			t.Fatal(err)
		}
		if ours, err := os.ReadFile(config.Source); err != nil || string(ours) != string(shared) {
			t.Errorf("%s is not internal/shellcfg's %s: %v", config.Source, c.shared, err)
		}
	}
	for unit, path := range map[string]string{"shell-zshrc": shellcfg.Zshrc, "shell-zsh-side": shellcfg.Side} {
		if got := u.File[unit].Path; got != path {
			t.Errorf("%s writes %q, want %q", unit, got, path)
		}
	}
	for name, want := range map[string][]string{
		"files/guest.zshrc.side": {"export ATUIN_DB_PATH=" + handles.HistoryDir + "/history.db\n"},
		"files/host.zshrc.side":  nil,
	} {
		side, err := os.ReadFile(name) //nolint:gosec // a file of the role, named above
		if err != nil {
			t.Fatal(err)
		}
		var exports []string
		for line := range strings.Lines(string(side)) {
			if strings.HasPrefix(line, "export ") {
				exports = append(exports, line)
			}
		}
		if !slices.Equal(exports, want) {
			t.Errorf("%s exports %q, want %q", name, exports, want)
		}
	}
}

// The lock of the shared files holds starship's and atuin's releases for both platforms, each with
// its sum. The sums are the lock's, which mise writes, so the test repeats none.
func TestShellLockHoldsTheTools(t *testing.T) {
	t.Parallel()
	var lock struct {
		Tools map[string][]map[string]any `toml:"tools"`
	}
	var c miseConfig
	readTOML(t, "../../guest/mise/mise.lock", &lock)
	readTOML(t, "mise.toml", &c)
	for _, tool := range []struct{ name, release string }{
		{starship, "https://github.com/starship/"},
		{atuin, "https://github.com/atuinsh/"},
	} {
		entries := lock.Tools[tool.name]
		if len(entries) != 1 || entries[0]["version"] != c.Tools[tool.name] {
			t.Fatalf("the lock holds %v, want one entry at %s", entries, c.Tools[tool.name])
		}
		for _, platform := range []string{"linux-x64", "linux-arm64"} {
			p, _ := entries[0]["platforms."+platform].(map[string]any)
			sum, _ := p["checksum"].(string)
			if url, _ := p["url"].(string); !strings.HasPrefix(sum, "sha256:") || !strings.HasPrefix(url, tool.release) {
				t.Errorf("%s %s: the lock holds %v, want its release with a SHA-256", tool.name, platform, p)
			}
		}
	}
}

// The host and each guest install zsh, and fzf and zoxide, whose lines the zshrc runs where they
// are installed. mise clones the zshrc's plugins where it looks for them, at the Mac's commits.
func TestShellInstallsZshAndThePlugins(t *testing.T) {
	t.Parallel()
	var mac miseConfig
	readTOML(t, "../../../macos/roles/zsh/mise.macos.toml", &mac)
	for _, file := range []string{"mise.guest.toml", "mise.host.toml"} {
		var side miseConfig
		readTOML(t, file, &side)
		for _, pkg := range []string{"apt:zsh", "apt:fzf", "apt:zoxide"} {
			if side.Bootstrap.Packages[pkg] != "latest" {
				t.Errorf("%s lacks %s", file, pkg)
			}
		}
		if _, ok := side.Bootstrap.Packages["apt:ble.sh"]; ok {
			t.Errorf("%s installs ble.sh, which state/shell-blesh purges", file)
		}
		if len(side.Bootstrap.Repos) != 2 || len(side.Bootstrap.Repos) != len(mac.Bootstrap.Repos) {
			t.Errorf("%s clones %d repositories, the Mac's %d; want the zshrc's two plugins",
				file, len(side.Bootstrap.Repos), len(mac.Bootstrap.Repos))
		}
		for dir, repo := range mac.Bootstrap.Repos {
			if got := side.Bootstrap.Repos[dir]; got["url"] != repo["url"] || got["ref"] != repo["ref"] {
				t.Errorf("%s clones %s as %v, want the Mac's %v", file, dir, got, repo)
			}
		}
	}
}
