package shell_test

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/pelletier/go-toml/v2"

	"github.com/zadykian/ws/internal/shellcfg"
	"github.com/zadykian/ws/ubuntu/handles"
)

// miseConfig is what the tests read of mise.guest.toml.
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

// linked are the tools that a unit links into /usr/local/bin: the unit, the tool and its program.
var linked = []struct{ unit, tool, program string }{
	{"shell-starship", starship, "github-starship-starship/%s/starship"},
	{"shell-atuin", atuin, "github-atuinsh-atuin/%s/atuin"},
}

// Each link names the version that [tools] pins, as mise names the directory, so that a bump of
// [tools] alone fails here.
func TestShellLinksNameThePinnedVersions(t *testing.T) {
	var c miseConfig
	var u unitsFile
	readTOML(t, "mise.guest.toml", &c)
	readTOML(t, "units.toml.tmpl", &u)
	for _, l := range linked {
		version := c.Tools[l.tool]
		if version == "" {
			t.Fatalf("[tools] pins no %s", l.tool)
		}
		if got, want := u.File[l.unit].Link, installs+fmt.Sprintf(l.program, version); got != want {
			t.Errorf("%s links to %q, want %q", l.unit, got, want)
		}
		for _, unit := range []string{"ws:file/" + l.unit, "ws:file/" + l.unit + "-config"} {
			if c.Bootstrap.Packages[unit] != "in-sync" {
				t.Errorf("mise.guest.toml lacks %s", unit)
			}
		}
	}
}

// Each unit writes its config where the bashrc's variable names it, the Mac's path too, and the
// bashrc runs each program where its link puts it. The guest alone keeps atuin's database on the
// volume that the guest and its forks share.
func TestShellConfigsAreShellcfgs(t *testing.T) {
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

// The lock holds starship's and atuin's releases for both platforms, at the sums that their
// releases publish.
func TestShellLockHoldsTheTools(t *testing.T) {
	var lock struct {
		Tools map[string][]map[string]any `toml:"tools"`
	}
	var c miseConfig
	readTOML(t, "../../guest/mise/mise.guest.lock", &lock)
	readTOML(t, "mise.guest.toml", &c)
	for _, tool := range []struct {
		name, release string
		sums          map[string]string
	}{
		{starship, "https://github.com/starship/", map[string]string{
			"linux-x64":   "354eb37cf2e7ccbaead900d07e7b2f20e3e981ad0b2e6ea1390572fc5cb1d136",
			"linux-arm64": "d29296faadd11db877086492dca0a3e8bb042ddaf9c3501323102a35ea20a499",
		}},
		{atuin, "https://github.com/atuinsh/", map[string]string{
			"linux-x64":   "666c459d10732bc675bb97c04b335bde3726702bc3a2108c78660cdd2f439f30",
			"linux-arm64": "a913dc6c1bc365b0de1f846908eb53a722ea81b2a9e7f326865a0e4d17af8430",
		}},
	} {
		entries := lock.Tools[tool.name]
		if len(entries) != 1 || entries[0]["version"] != c.Tools[tool.name] {
			t.Fatalf("the lock holds %v, want one entry at %s", entries, c.Tools[tool.name])
		}
		for platform, sum := range tool.sums {
			p, _ := entries[0]["platforms."+platform].(map[string]any)
			if url, _ := p["url"].(string); p["checksum"] != "sha256:"+sum || !strings.HasPrefix(url, tool.release) {
				t.Errorf("%s %s: the lock holds %v, want its release at sha256:%s", tool.name, platform, p, sum)
			}
		}
	}
}

// fzf lists files and directories by fd, which skips what git ignores. ble.sh's imports run at
// once: with -d the keys' would load after atuin's init and take Ctrl+R from it.
func TestBashrcListsByFd(t *testing.T) {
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
