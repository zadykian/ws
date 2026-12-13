package fresh_test

import (
	"encoding/json"
	"strings"
	"testing"
)

// configFile is the config that file/fresh-config writes on a guest, with the theme beside it. A
// second plan of either changes nothing.
func configFile(t *testing.T) []byte {
	m, us := loadUnits(t, "amd64")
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
