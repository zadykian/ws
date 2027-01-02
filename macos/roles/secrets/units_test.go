package secrets_test

import (
	"os/exec"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/engine/core/step"
	"github.com/zadykian/ws/macos/facts"
	"github.com/zadykian/ws/macos/roles/rolestest"
	"github.com/zadykian/ws/macos/roles/secrets"
)

// misesTool is where mise installs the tree's tool name.
func misesTool(name string) string {
	return "/Users/v/.local/share/mise/installs/" + name + "/VERSION/" + name
}

// macUnits loads the role's units on a Mac of the user v, with mise's tools.
func macUnits(t *testing.T, m *effecttest.Machine) []kind.Unit {
	units, _ := rolestest.Units(t, m, facts.Mac{User: "v", Home: "/Users/v", ToolPath: misesTool},
		rolestest.Specs(t, "secrets/units.toml.tmpl"))
	return units
}

func exitOne() error {
	return exec.Command("sh", "-c", "exit 1").Run()
}

// fnox and ws's own age run age-plugin-tag for the Nano's recipient, which the plugin's copy serves.
func TestAgePluginTagIsLinkedToThePlugin(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	for _, name := range []string{"fnox", "age-plugin-yubikey"} {
		m.Files[misesTool(name)] = []byte(name)
	}
	if _, err := step.Run(t.Context(), kind.Steps(macUnits(t, m)), &effecttest.Out{}, false); err != nil {
		t.Fatal(err)
	}
	if got := m.Links["/usr/local/bin/age-plugin-tag"]; got != secrets.Plugin {
		t.Errorf("/usr/local/bin/age-plugin-tag -> %q, want %q", got, secrets.Plugin)
	}
}
