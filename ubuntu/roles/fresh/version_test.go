package fresh_test

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/pelletier/go-toml/v2"
)

// tool is the name of Fresh in mise's [tools] on each side.
const tool = "github:sinelaw/fresh"

// pinned is the version of Fresh that the mise config at path pins.
func pinned(t *testing.T, path string) string {
	text, err := os.ReadFile(path) //nolint:gosec // a mise config of the tree, named by the test
	if err != nil {
		t.Fatal(err)
	}
	var c struct {
		Tools map[string]string `toml:"tools"`
	}
	if err := toml.Unmarshal(text, &c); err != nil {
		t.Fatal(err)
	}
	if c.Tools[tool] == "" {
		t.Fatalf("%s pins no %s", path, tool)
	}
	return c.Tools[tool]
}

// execLine is the wrapper's exec of Fresh, with the program's path.
var execLine = regexp.MustCompile(`(?m)^exec (\S+) "\$@"$`)

// The action list belongs to one version of Fresh, so a bump fails here until the list follows.
func TestTheActionListNamesThePinnedVersion(t *testing.T) {
	data, err := os.ReadFile("../../../internal/fresh/actions.txt")
	if err != nil {
		t.Fatal(err)
	}
	line, _, _ := strings.Cut(string(data), "\n")
	if want := "Fresh " + pinned(t, "mise.guest.toml") + ":"; !strings.Contains(line, want) {
		t.Errorf("the list's first line %q lacks %q: list the actions of the new version", line, want)
	}
}

// The wrapper names mise's Fresh by its path, which holds the version, as mise names the directory
// by the tool with each ':' and '/' made '-'. A bump of [tools] alone fails here.
func TestTheWrapperRunsTheToolsFresh(t *testing.T) {
	want := "/root/.local/share/mise/installs/github-sinelaw-fresh/" + pinned(t, "mise.guest.toml") + "/fresh"
	if got := execLine.FindStringSubmatch(string(wrapper)); got == nil || got[1] != want {
		t.Errorf("the wrapper runs %q, want %s", got, want)
	}
}

// Every side runs one version of Fresh, so the config, its keys, the action list and the wrapper
// suit each.
func TestFreshIsOneVersionOnEachSide(t *testing.T) {
	guest := pinned(t, "mise.guest.toml")
	for side, path := range map[string]string{"host": "mise.host.toml", "Mac": "../../../macos/roles/fresh/mise.macos.toml"} {
		if v := pinned(t, path); v != guest {
			t.Errorf("the guest pins Fresh %s, the %s %s: bump each", guest, side, v)
		}
	}
}
