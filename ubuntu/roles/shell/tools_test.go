package shell_test

import (
	"os"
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
		Packages map[string]string `toml:"packages"`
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
// and the guest's env file lists both units and their configs.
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
	var c miseConfig
	readTOML(t, "mise.guest.toml", &c)
	for _, unit := range []string{"shell-starship", "shell-starship-config", "shell-atuin", "shell-atuin-config"} {
		if c.Bootstrap.Packages["ws:file/"+unit] != "in-sync" {
			t.Errorf("mise.guest.toml lacks ws:file/%s", unit)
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

// Each unit writes its config where the bashrc's variable names it, the Mac's path too, and the
// bashrc runs each program where its link puts it. The guest alone keeps atuin's database on the
// volume that the guest and its forks share.
func TestShellConfigsAreShellcfgs(t *testing.T) {
	t.Parallel()
	var u unitsFile
	readTOML(t, "units.toml.tmpl", &u)
	rc, err := os.ReadFile("files/bashrc")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ unit, path, shared, line string }{
		{"shell-starship", shellcfg.Starship, "starship.toml", "export STARSHIP_CONFIG=" + shellcfg.Starship},
		{"shell-atuin", shellcfg.AtuinDir + "/config.toml", "atuin.toml",
			"export ATUIN_CONFIG_DIR=" + shellcfg.AtuinDir + " ATUIN_DB_PATH=" + handles.HistoryDir + "/history.db"},
	} {
		config := u.File[c.unit+"-config"]
		if config.Path != c.path {
			t.Errorf("%s-config writes %q, want %q", c.unit, config.Path, c.path)
		}
		for _, line := range []string{c.line, `eval "$(` + u.File[c.unit].Path + ` init bash)"`} {
			if !strings.Contains(string(rc), line) {
				t.Errorf("files/bashrc lacks %q", line)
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
}

// starship's init follows ble.sh's, so that it hooks ble.sh, and ws's history drop is in
// PROMPT_COMMAND before it.
func TestBashrcKeepsTheHistoryDropFirst(t *testing.T) {
	t.Parallel()
	text, err := os.ReadFile("files/bashrc")
	if err != nil {
		t.Fatal(err)
	}
	rc := string(text)
	drop := strings.Index(rc, `PROMPT_COMMAND="_ws_history_drop`)
	ble := strings.Index(rc, "source -- /usr/share/blesh/ble.sh")
	init := strings.Index(rc, "starship init bash")
	if drop < 0 || ble < 0 || init < 0 || drop > init || ble > init {
		t.Errorf("files/bashrc: the drop at %d, ble.sh at %d, starship's init at %d; want both before the init",
			drop, ble, init)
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

// fzf lists files and directories by fd, which skips what git ignores. ble.sh's imports run at
// once: with -d the keys' would load after atuin's init and take Ctrl+R from it.
func TestBashrcListsByFd(t *testing.T) {
	t.Parallel()
	var c miseConfig
	readTOML(t, "mise.guest.toml", &c)
	for _, pkg := range []string{"apt:fzf", "apt:zoxide"} {
		if c.Bootstrap.Packages[pkg] != "latest" {
			t.Errorf("mise.guest.toml lacks %s", pkg)
		}
	}
	text, err := os.ReadFile("files/bashrc")
	if err != nil {
		t.Fatal(err)
	}
	rc := string(text)
	for _, line := range []string{
		"export FZF_DEFAULT_COMMAND='fd --type f --hidden --exclude .git'",
		"export FZF_CTRL_T_COMMAND=$FZF_DEFAULT_COMMAND",
		"export FZF_ALT_C_COMMAND='fd --type d --hidden --exclude .git'",
		"\n    ble-import integration/fzf-key-bindings\n",
		"\n    ble-import integration/fzf-completion\n",
		`eval "$(zoxide init bash)"`,
	} {
		if !strings.Contains(rc, line) {
			t.Errorf("files/bashrc lacks %q", line)
		}
	}
	ble := strings.Index(rc, "source -- /usr/share/blesh/ble.sh")
	fzf := strings.Index(rc, "ble-import integration/fzf-key-bindings")
	atuin := strings.Index(rc, "atuin init bash")
	starship := strings.Index(rc, "starship init bash")
	if ble > fzf || fzf > atuin || atuin > starship {
		t.Errorf("files/bashrc: ble.sh at %d, fzf's import at %d, atuin's init at %d, starship's init at %d; "+
			"want them in that order, so that atuin binds Ctrl+R after fzf", ble, fzf, atuin, starship)
	}
}
