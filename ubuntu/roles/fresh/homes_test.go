package fresh_test

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/zadykian/ws/ubuntu/roles/rolestest"
)

// configFile is the config that file/fresh-config writes on a guest, with the theme beside it. A
// second plan of either changes nothing.
func configFile(t *testing.T) []byte {
	m, us := guestUnits(t)
	if err := runUnits(t, us, "file/fresh-config", "file/fresh-theme"); err != nil {
		t.Fatal(err)
	}
	if _, ok := m.Files["/root/.config/fresh/themes/jetbrains-dark.json"]; !ok {
		t.Error("no theme")
	}
	for _, name := range []string{"file/fresh-config", "file/fresh-theme"} {
		if got := rolestest.Changes(t, rolestest.Unit(t, us, name)); len(got) != 0 {
			t.Errorf("%s: second plan = %q, want none", name, got)
		}
	}
	return m.Files["/root/.config/fresh/config.json"]
}

// Root runs Fresh on a guest, so each server is root's or a link that any user runs.
func TestTheServersSitUnderRootsHome(t *testing.T) {
	t.Parallel()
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

// The host writes the guest's files, as its shells edit by the same Fresh.
func TestTheHostWritesTheGuestsFiles(t *testing.T) {
	t.Parallel()
	guest, gus := guestUnits(t)
	if err := runUnits(t, gus, "file/fresh-config", "file/fresh-theme", "file/fresh-wrapper", "file/fresh-profile"); err != nil {
		t.Fatal(err)
	}
	host, us := rolestest.HostUnits(t, pinned(t))
	if err := runUnits(t, us); err != nil {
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
