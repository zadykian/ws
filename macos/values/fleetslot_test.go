package values

import (
	"fmt"
	"strings"
	"testing"

	"github.com/zadykian/ws/internal/slot"
)

func TestFreeSlot(t *testing.T) {
	t.Parallel()
	f := fleetOf(map[string]string{"ws": Text("WS_SLOT", "0"), "box": Text("WS_SLOT", "1"),
		"lab": Text("WS_SLOT", "3"), "bad": Text("WS_SLOT", "4", "WS_PUBLIC_SSH_PORT", "22")})
	if s, ok := f.FreeSlot(); !ok || s != 2 {
		t.Errorf("FreeSlot = %d, %v; want 2", s, ok)
	}
	// A file that sets no slot holds 0, its default.
	if s, ok := fleetOf(map[string]string{"ws": "", "box": Text("WS_SLOT", "1")}).FreeSlot(); !ok || s != 2 {
		t.Errorf("FreeSlot beside a file with no slot = %d, %v; want 2", s, ok)
	}
	if s, ok := (Fleet{}).FreeSlot(); !ok || s != 0 {
		t.Errorf("FreeSlot of no server = %d, %v; want 0", s, ok)
	}
	full := map[string]string{}
	for n := range slot.Last + 1 {
		full[fmt.Sprintf("s%d", n)] = Text("WS_SLOT", fmt.Sprint(n))
	}
	if s, ok := fleetOf(full).FreeSlot(); ok {
		t.Errorf("FreeSlot of a full fleet = %d; want none", s)
	}
	// A file refused for its pairs keeps its slot.
	if s, _ := fleetOf(map[string]string{"ws": Text("WS_SLOT", "0"), "bad": Text("WS_SLOT", "1", "WS_PUBLIC_SSH_PORT", "22")}).FreeSlot(); s != 2 {
		t.Errorf("FreeSlot beside a refused file at 1 = %d; want 2", s)
	}
}

func TestAdmitsRefusesWhatAnotherServerTakes(t *testing.T) {
	t.Parallel()
	f := fleetOf(map[string]string{"ws": Text("WS_SLOT", "0", "WS_TARGET", "cloud", "WS_PUBLIC_ADDRESS", "vm.example",
		"WS_PUBLIC_SSH_PORT", "22")})
	if err := f.Admits(dirPath, "lab", Text("WS_SLOT", "1")); err != nil {
		t.Errorf("Admits refused a free slot: %v", err)
	}
	for text, want := range map[string]string{
		Text("WS_SLOT", "0"): "WS_SLOT=0 is server ws's too",
		Text("WS_SLOT", "1", "WS_TARGET", "cloud", "WS_PUBLIC_ADDRESS", "vm.example", "WS_PUBLIC_SSH_PORT", "22"): "WS_PUBLIC_SSH_PORT=22 is server ws's too",
		Text("WS_SLOT", "1", "WS_TARGET", "cloud", "WS_PUBLIC_ADDRESS", "vm.example", "WS_PUBLIC_SSH_PORT", "22",
			"WS_CABLE_SERVICE", "USB LAN"): "WS_TARGET=cloud takes no WS_CABLE_SERVICE",
	} {
		err := f.Admits(dirPath, "lab", text)
		if err == nil || !strings.Contains(err.Error(), want) || !strings.HasPrefix(err.Error(), ServerPath(dirPath, "lab")) {
			t.Errorf("Admits(%q) = %v; want %q in lab's file's words", text, err, want)
		}
	}
	// A server's own file is no clash with its new text.
	if err := f.Admits(dirPath, "ws", Text("WS_SLOT", "0")); err != nil {
		t.Errorf("Admits refused ws's own slot: %v", err)
	}
}
