package shell_test

import (
	"os"
	"strings"
	"testing"

	"github.com/pelletier/go-toml/v2"

	"github.com/zadykian/ws/internal/shellcfg"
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

// starship is the tool's name in [tools], and the program's path in mise's install of it.
const (
	starship        = "github:starship/starship"
	starshipInstall = "/root/.local/share/mise/installs/github-starship-starship/"
)

// The link names the version that [tools] pins, as mise names the directory, so that a bump of
// [tools] alone fails here.
func TestShellLinksNameThePinnedVersions(t *testing.T) {
	var c miseConfig
	var u unitsFile
	readTOML(t, "mise.guest.toml", &c)
	readTOML(t, "units.toml.tmpl", &u)
	version := c.Tools[starship]
	if version == "" {
		t.Fatalf("[tools] pins no %s", starship)
	}
	if got, want := u.File["shell-starship"].Link, starshipInstall+version+"/starship"; got != want {
		t.Errorf("shell-starship links to %q, want %q", got, want)
	}
	for _, unit := range []string{"ws:file/shell-starship", "ws:file/shell-starship-config"} {
		if c.Bootstrap.Packages[unit] != "in-sync" {
			t.Errorf("mise.guest.toml lacks %s", unit)
		}
	}
}

// The unit writes the config where the bashrc's STARSHIP_CONFIG names it, the Mac's path too, and
// the bashrc runs the program where the link puts it.
func TestShellConfigsAreShellcfgs(t *testing.T) {
	var u unitsFile
	readTOML(t, "units.toml.tmpl", &u)
	if got := u.File["shell-starship-config"].Path; got != shellcfg.Starship {
		t.Errorf("shell-starship-config writes %q, want %q", got, shellcfg.Starship)
	}
	rc, err := os.ReadFile("files/bashrc")
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range []string{
		"export STARSHIP_CONFIG=" + shellcfg.Starship,
		`eval "$(` + u.File["shell-starship"].Path + ` init bash)"`,
	} {
		if !strings.Contains(string(rc), line) {
			t.Errorf("files/bashrc lacks %q", line)
		}
	}
	shared, err := os.ReadFile("../../../internal/shellcfg/starship.toml")
	if err != nil {
		t.Fatal(err)
	}
	if ours, err := os.ReadFile(u.File["shell-starship-config"].Source); err != nil || string(ours) != string(shared) {
		t.Errorf("%s is not internal/shellcfg's starship.toml: %v", u.File["shell-starship-config"].Source, err)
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

// The lock holds starship's release for both platforms, at the sums that its release publishes.
func TestShellLockHoldsStarship(t *testing.T) {
	var lock struct {
		Tools map[string][]map[string]any `toml:"tools"`
	}
	var c miseConfig
	readTOML(t, "../../guest/mise/mise.guest.lock", &lock)
	readTOML(t, "mise.guest.toml", &c)
	entries := lock.Tools[starship]
	if len(entries) != 1 || entries[0]["version"] != c.Tools[starship] {
		t.Fatalf("the lock holds %v, want one entry at %s", entries, c.Tools[starship])
	}
	for platform, sum := range map[string]string{
		"linux-x64":   "354eb37cf2e7ccbaead900d07e7b2f20e3e981ad0b2e6ea1390572fc5cb1d136",
		"linux-arm64": "d29296faadd11db877086492dca0a3e8bb042ddaf9c3501323102a35ea20a499",
	} {
		p, _ := entries[0]["platforms."+platform].(map[string]any)
		if url, _ := p["url"].(string); p["checksum"] != "sha256:"+sum || !strings.HasPrefix(url, "https://github.com/starship/") {
			t.Errorf("%s: the lock holds %v, want starship's release at sha256:%s", platform, p, sum)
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
	starship := strings.Index(rc, "starship init bash")
	if ble > fzf || fzf > starship {
		t.Errorf("files/bashrc: ble.sh at %d, fzf's import at %d, starship's init at %d; want them in that order",
			ble, fzf, starship)
	}
}
