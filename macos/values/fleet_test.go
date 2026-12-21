package values

import (
	"errors"
	"io/fs"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/internal/slot"
)

// fleetOf returns the read of a machine with each server's file by name.
func fleetOf(files map[string]string) Fleet {
	m := machineWith()
	for name, text := range files {
		m.Dirs[dirPath+"/"+name] = 0o755
		m.Files[ServerPath(dirPath, name)] = []byte(text)
	}
	return ReadFleet(m, dirPath)
}

func TestFleetGivesEachServerItsRefusalAlone(t *testing.T) {
	t.Parallel()
	slot := slotted("1")
	f := fleetOf(map[string]string{"ws": slotted("0"), "box": slot, "lab": slot, "bad": Text("WS_SLOT", "999"),
		"hub": Text("WS_SLOT", "2", "WS_PUBLIC_ADDRESS", "a.test")})
	if got, want := strings.Join(f.Names(), " "), "bad box hub lab ws"; got != want {
		t.Errorf("Names = %q, want %q", got, want)
	}
	for _, name := range []string{"ws"} {
		if s, _ := f.Server(name); s.Err != nil {
			t.Errorf("%s is refused: %v", name, s.Err)
		}
	}
	box, _ := f.Server("box")
	if want := "WS_SLOT=1 is server lab's too"; box.Err == nil || !strings.Contains(box.Err.Error(), want) ||
		!strings.HasPrefix(box.Err.Error(), box.File+": ") {
		t.Errorf("box's refusal = %v, want %q in box's file's words", box.Err, want)
	}
	// Each line of hub passes, and the address with no port refuses it.
	for _, name := range []string{"bad", "hub"} {
		if s, _ := f.Server(name); s.Err == nil || s.Conf != (Conf{}) {
			t.Errorf("%s = %+v, want a refusal and no values", name, s)
		}
	}
	if got := len(f.Accepted()); got != 1 {
		t.Errorf("Accepted holds %d servers, want ws alone", got)
	}
}

// TestFleetLeavesARefusedFileOutOfTheClashes: a bad file takes no slot from a good one.
func TestFleetLeavesARefusedFileOutOfTheClashes(t *testing.T) {
	t.Parallel()
	f := fleetOf(map[string]string{"ws": slotted("1"), "lab": Text("WS_SLOT", "1", "WS_PUBLIC_SSH_PORT", "0")})
	if ws, _ := f.Server("ws"); ws.Err != nil {
		t.Errorf("ws is refused: %v", ws.Err)
	}
}

func TestFleetRefusesEachRefusedServerInTheSiblingsWords(t *testing.T) {
	t.Parallel()
	f := fleetOf(map[string]string{"ws": Text("WS_SLOT", "999")})
	err := f.Refused()
	if want := "server ws: " + ServerPath(dirPath, "ws") + ", line 1: WS_SLOT=999"; err == nil ||
		!strings.HasPrefix(err.Error(), want) || !strings.HasSuffix(err.Error(), BadFileHint("ws")) {
		t.Errorf("Refused = %v, want %q first and the hint last", err, want)
	}
	if fleetOf(map[string]string{"ws": slotted("0")}).Refused() != nil {
		t.Error("Refused names a server that nothing refuses")
	}
}

func TestFleetWithoutTakesTheServersClashesAway(t *testing.T) {
	t.Parallel()
	f := fleetOf(map[string]string{"ws": slotted("1"), "lab": slotted("1")})
	if f.Refused() == nil {
		t.Fatal("two servers at one slot are accepted")
	}
	if err := f.Without("ws").Refused(); err != nil {
		t.Errorf("Without(ws).Refused = %v, want none", err)
	}
	if got := f.Names(); len(got) != 2 {
		t.Errorf("Without changed the fleet: %v", got)
	}
}

func TestFleetLoadRefusesAServersBadFile(t *testing.T) {
	t.Parallel()
	m := machineWith("ws")
	m.Files[ServerPath(dirPath, "ws")] = []byte(Text("WS_PUBLIC_ADDRESS", "r.example", "WS_PUBLIC_SSH_PORT", "22"))
	c, err := ReadFleet(m, dirPath).Load("ws")
	if err != nil || c.PublicAddress != "r.example" {
		t.Errorf("Load = %+v, %v", c, err)
	}
	m.Files[ServerPath(dirPath, "ws")] = []byte(Text("WS_NOPE", "1"))
	_, err = ReadFleet(m, dirPath).Load("ws")
	if err == nil || !strings.Contains(err.Error(), "unknown key WS_NOPE") {
		t.Errorf("Load = %v, want the refusal of the file", err)
	}
	if _, err := ReadFleet(m, dirPath).Load("none"); err == nil {
		t.Error("Load named a server that is none")
	}
}

func TestFleetReadsNoServerBesideAMissingServersDir(t *testing.T) {
	t.Parallel()
	m := machineWith()
	delete(m.Dirs, dirPath)
	if f := ReadFleet(m, dirPath); len(f.Servers) != 0 || f.NamesErr != nil || errors.Join(f.Refused()) != nil {
		t.Errorf("ReadFleet = %+v, want an empty fleet", f)
	}
}

// The slot is the file's own even where another key is refused, and 0 where the file sets none.
func TestServerSlotIsItsFiles(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		text string
		want slot.Slot
	}{
		"a good file":         {slotted("3"), 3},
		"no slot":             {way("203.0.113.7", "22"), 0},
		"an empty file":       {"", 0},
		"an empty slot":       {"WS_SLOT:\n", 0},
		"a null slot":         {"WS_SLOT: null\n", 0},
		"no port":             {Text("WS_SLOT", "1", "WS_PUBLIC_ADDRESS", "a.test"), 1},
		"a bad port":          {Text("WS_SLOT", "2", "WS_PUBLIC_SSH_PORT", "x"), 2},
		"a bad address first": {Text("WS_PUBLIC_ADDRESS", "a_b", "WS_SLOT", "4"), 4},
		"an unknown key":      {Text("WS_NOPE", "1", "WS_SLOT", "5"), 5},
	} {
		s, _ := fleetOf(map[string]string{"srv": tc.text}).Server("srv")
		if got, err := s.Slot(); err != nil || got != tc.want {
			t.Errorf("%s: Slot = %d, %v; want %d", name, got, err, tc.want)
		}
	}
}

// A slot that another server's file holds too is still the file's own.
func TestServerSlotTakesAClash(t *testing.T) {
	t.Parallel()
	s, _ := fleetOf(map[string]string{"srv": slotted("1"), "hub": slotted("1")}).Server("srv")
	if got, err := s.Slot(); s.Err == nil || err != nil || got != 1 {
		t.Errorf("Err = %v, Slot = %d, %v; want a clash and slot 1", s.Err, got, err)
	}
}

func TestServerSlotRefusesASlotThatDoesNotRead(t *testing.T) {
	t.Parallel()
	for text, want := range map[string]string{
		"WS_PUBLIC_SSH_PORT: x\nWS_SLOT: 16\n": ", line 2: WS_SLOT=16 is not a number from 0 to 15",
		"WS_SLOT: 1\nWS_SLOT: 2\n":             ", line 2: WS_SLOT is set already, on line 1",
		"WS_SLOT:\nWS_SLOT: 2\n":               ", line 2: WS_SLOT is set already, on line 1",
		"WS_SLOT: [3]\n":                       ", line 1: WS_SLOT takes one value, not a list or a table",
		"WS_SLOT: 3\nWS_PUBLIC_ADDRESS: [a\n":  ", line 2: not YAML: did not find expected ',' or ']'",
		"WS_SLOT: 3\nno pair\n":                ", line 2: " + oneLine,
	} {
		s, _ := fleetOf(map[string]string{"srv": text}).Server("srv")
		if got, err := s.Slot(); err == nil || err.Error() != s.File+want {
			t.Errorf("%q: Slot = %d, %v; want %q alone", text, got, err, s.File+want)
		}
	}
}

func TestServerSlotRefusesAnUnreadableFile(t *testing.T) {
	t.Parallel()
	m := machineWith("srv")
	file := ServerPath(dirPath, "srv")
	m.Root[file] = effect.Attrs{Mode: 0o600}
	s, held := ReadFleet(m, dirPath).Server("srv")
	if got, err := s.Slot(); !held || !errors.Is(err, fs.ErrPermission) || !strings.Contains(err.Error(), file) {
		t.Errorf("held = %t, Slot = %d, %v; want a refusal that names %s", held, got, err, file)
	}
}
