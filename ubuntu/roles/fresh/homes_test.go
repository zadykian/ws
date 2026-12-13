package fresh_test

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/engine/core/step"
	"github.com/zadykian/ws/ubuntu/roles/rolestest"
)

// configFile is the config that file/fresh-config writes on a guest, with the theme beside it. A
// second plan of either changes nothing.
func configFile(t *testing.T) []byte {
	m, us := loadUnits(t)
	if err := runUnits(t, us, "file/fresh-config", "file/fresh-theme"); err != nil {
		t.Fatal(err)
	}
	if _, ok := m.Files["/root/.config/fresh/themes/jetbrains-dark.json"]; !ok {
		t.Error("no theme")
	}
	for _, name := range []string{"file/fresh-config", "file/fresh-theme"} {
		if p, err := us[name].Step.Plan(t.Context()); err != nil || len(p.Changes) != 0 {
			t.Errorf("%s: second plan = %v, %v; want none", name, p.Changes, err)
		}
	}
	return m.Files["/root/.config/fresh/config.json"]
}

// Root runs Fresh on a guest, so each server is root's or a link that any user runs.
func TestTheServersSitUnderRootsHome(t *testing.T) {
	var c struct {
		LSP map[string][]struct{ Command string } `json:"lsp"`
	}
	if err := json.Unmarshal(withoutComments(configFile(t)), &c); err != nil {
		t.Fatal(err)
	}
	n := 0
	for language, list := range c.LSP {
		for _, s := range list {
			n++
			if !strings.HasPrefix(s.Command, "/root/") && !strings.HasPrefix(s.Command, "/usr/local/bin/") {
				t.Errorf("%s: command %q, want it under /root or /usr/local/bin", language, s.Command)
			}
		}
	}
	if n == 0 {
		t.Error("the config starts no server")
	}
}

// The host writes the guest's config, theme and wrapper, as its shells edit by the same Fresh.
func TestTheHostWritesTheGuestsFiles(t *testing.T) {
	guest, gus := loadUnits(t)
	if err := runUnits(t, gus, "file/fresh-config", "file/fresh-theme", "file/fresh-wrapper"); err != nil {
		t.Fatal(err)
	}
	host, us := rolestest.HostUnits(t, rolestest.Specs(t, "fresh/units.toml.tmpl", "fresh/files/config.json.tmpl",
		"fresh/files/themes/jetbrains-dark.json", "fresh/files/fresh"))
	if _, err := step.Run(t.Context(), kind.Steps(us), &effecttest.Out{}, false); err != nil {
		t.Fatal(err)
	}
	if len(host.Files) != len(guest.Files) {
		t.Errorf("the host writes %d files, the guest %d", len(host.Files), len(guest.Files))
	}
	for path, want := range guest.Files {
		if got, ok := host.Files[path]; !ok || !bytes.Equal(got, want) || host.Modes[path] != guest.Modes[path] {
			t.Errorf("%s: the host's differs from the guest's", path)
		}
	}
}
