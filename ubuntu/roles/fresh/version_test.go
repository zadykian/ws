package fresh_test

import (
	"os"
	"strings"
	"testing"

	"github.com/pelletier/go-toml/v2"
)

// The action list belongs to one version of Fresh, so a bump fails here until the list follows.
func TestTheActionListNamesThePinnedVersion(t *testing.T) {
	data, err := os.ReadFile("../../../internal/fresh/actions.txt")
	if err != nil {
		t.Fatal(err)
	}
	line, _, _ := strings.Cut(string(data), "\n")
	pin, err := os.ReadFile("units.toml.tmpl")
	if err != nil {
		t.Fatal(err)
	}
	var units struct {
		Deb struct{ Fresh struct{ Version string } }
	}
	if err := toml.Unmarshal(pin, &units); err != nil {
		t.Fatal(err)
	}
	version, _, _ := strings.Cut(units.Deb.Fresh.Version, "-")
	if want := "Fresh " + version + ":"; !strings.Contains(line, want) {
		t.Errorf("the list's first line %q lacks %q: list the actions of the new version", line, want)
	}
}
