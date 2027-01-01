package secrets_test

import (
	"os"
	"os/exec"
	"testing"
	"testing/fstest"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/engine/core/step"
	"github.com/zadykian/ws/macos/facts"
	"github.com/zadykian/ws/macos/roles/secrets"
)

// Where mise installs the tree's fnox and age-plugin-yubikey.
const (
	misesFnox   = "/Users/v/.local/share/mise/installs/github-jdx-fnox/VERSION/fnox"
	misesPlugin = "/Users/v/.local/share/mise/installs/age-plugin-yubikey/VERSION/age-plugin-yubikey"
)

// runs is the prefix of each line that a state unit runs, with the PATH it gives.
const runs = "env PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin sh -c "

// copyCheck returns the line that checks the tool name's copy in /usr/local/bin against mise's, at
// from.
func copyCheck(name, from string) string {
	dst := "/usr/local/bin/" + name
	return runs + "cmp -s \"$1\" " + dst + " && [ \"$(stat -f %u:%g:%Lp " + dst + ")\" = 0:0:755 ] sh " + from
}

// macUnits loads the role's units on a Mac of the user v, with mise's tools.
func macUnits(t *testing.T, m *effecttest.Machine) []kind.Unit {
	text, err := os.ReadFile("units.toml.tmpl")
	if err != nil {
		t.Fatal(err)
	}
	fsys := fstest.MapFS{"secrets/units.toml.tmpl": &fstest.MapFile{Data: text}}
	units, err := kind.Load(kind.Env{M: m, Out: &effecttest.Out{}, System: kind.MacOS, User: "v",
		Data: facts.Mac{User: "v", Home: "/Users/v",
			Secrets: facts.Secrets{FnoxFrom: misesFnox, PluginFrom: misesPlugin}}}, fsys)
	if err != nil {
		t.Fatal(err)
	}
	return units
}

func exitOne() error {
	return exec.Command("sh", "-c", "exit 1").Run()
}

// fnox and ws's own age run age-plugin-tag for the Nano's recipient, which the plugin's copy serves.
func TestAgePluginTagIsLinkedToThePlugin(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	for name, from := range map[string]string{"fnox": misesFnox, "age-plugin-yubikey": misesPlugin} {
		m.Results[copyCheck(name, from)] = effecttest.Result{}
	}
	if _, err := step.Run(t.Context(), kind.Steps(macUnits(t, m)), &effecttest.Out{}, false); err != nil {
		t.Fatal(err)
	}
	if got := m.Links["/usr/local/bin/age-plugin-tag"]; got != secrets.Plugin {
		t.Errorf("/usr/local/bin/age-plugin-tag -> %q, want %q", got, secrets.Plugin)
	}
}
