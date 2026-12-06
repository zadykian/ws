package rex_test

import (
	"os"
	"testing"
)

// The Mac's module is the guest's text, byte for byte. A spec reads its sources in its own role's
// directory alone, so the Mac holds a copy, and a change of one goes into the other.
func TestModuleIsTheGuestsText(t *testing.T) {
	guest, err := os.ReadFile("../../../ubuntu/roles/rex/files/ws.lua")
	if err != nil {
		t.Fatal(err)
	}
	mac, err := os.ReadFile("files/ws.lua")
	if err != nil {
		t.Fatal(err)
	}
	if string(mac) != string(guest) {
		t.Error("macos/roles/rex/files/ws.lua differs from ubuntu/roles/rex/files/ws.lua: copy the guest's file")
	}
}
