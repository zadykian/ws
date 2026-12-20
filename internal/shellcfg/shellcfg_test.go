package shellcfg_test

import (
	"os"
	"strings"
	"testing"

	"github.com/pelletier/go-toml/v2"

	"github.com/zadykian/ws/engine/core/resource/file"
)

// starship is what the tests read of starship.toml.
type starship struct {
	Format   string `toml:"format"`
	Hostname struct {
		SSHOnly *bool `toml:"ssh_only"`
	} `toml:"hostname"`
	Status struct {
		Disabled *bool `toml:"disabled"`
	} `toml:"status"`
}

func readStarship(t *testing.T) (string, starship) {
	t.Helper()
	text, err := os.ReadFile("starship.toml")
	if err != nil {
		t.Fatal(err)
	}
	var c starship
	if err := toml.Unmarshal(text, &c); err != nil {
		t.Fatal(err)
	}
	return string(text), c
}

// starship shows the name where SSH_CONNECTION is set alone by default, which neither a fork's shell
// nor a Rex pane's has.
func TestStarshipShowsTheHostOutsideSSH(t *testing.T) {
	t.Parallel()
	if _, c := readStarship(t); c.Hostname.SSHOnly == nil || *c.Hostname.SSHOnly {
		t.Errorf("[hostname] ssh_only = %v, want false", c.Hostname.SSHOnly)
	}
}

// Rex's iPad app has the regular JetBrains Mono, not its Nerd Font, whose glyphs sit in Unicode's
// private use areas.
func TestStarshipHoldsNoPrivateUseGlyph(t *testing.T) {
	t.Parallel()
	text, _ := readStarship(t)
	for n, line := range strings.Split(text, "\n") {
		for _, r := range line {
			if r >= 0xE000 && r <= 0xF8FF || r >= 0xF0000 {
				t.Errorf("line %d holds %U, a private use glyph", n+1, r)
			}
		}
	}
}

// The prompt shows the name, the directory, git's branch and state, and a long command's time. It
// shows a failed command's code too, which starship's status module leaves out by default.
func TestStarshipShowsTheIssuesModules(t *testing.T) {
	t.Parallel()
	text, c := readStarship(t)
	for _, module := range []string{"hostname", "directory", "git_branch", "git_state", "cmd_duration", "status"} {
		if !strings.Contains(c.Format, "$"+module) {
			t.Errorf("format %q lacks $%s", c.Format, module)
		}
	}
	if c.Status.Disabled == nil || *c.Status.Disabled {
		t.Errorf("[status] disabled = %v, want false", c.Status.Disabled)
	}
	// The units that write the file refuse to replace one whose first line lacks ws's mark.
	if first, _, _ := strings.Cut(text, "\n"); first != "# "+file.Mark+", whose next run replaces any change made here." {
		t.Errorf("first line = %q, want ws's mark", first)
	}
}
