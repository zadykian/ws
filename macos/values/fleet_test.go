package values

import (
	"errors"
	"io/fs"
	"slices"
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
	f := fleetOf(map[string]string{"srv": slotted("0"), "db": slot, "lab": slot, "bad": Text("WS_SLOT", "999"),
		"hub": Text("WS_SLOT", "2", "WS_PUBLIC_ADDRESS", "a.test")})
	if got, want := strings.Join(f.Names(), " "), "bad db hub lab srv"; got != want {
		t.Errorf("Names = %q, want %q", got, want)
	}
	for _, name := range []string{"srv"} {
		if s, _ := f.Server(name); s.Err != nil {
			t.Errorf("%s is refused: %v", name, s.Err)
		}
	}
	db, _ := f.Server("db")
	if want := "WS_SLOT=1 is server lab's too"; db.Err == nil || !strings.Contains(db.Err.Error(), want) ||
		!strings.HasPrefix(db.Err.Error(), db.File+": ") {
		t.Errorf("db's refusal = %v, want %q in db's file's words", db.Err, want)
	}
	// Each key of hub passes, and the address with no port refuses it.
	for _, name := range []string{"bad", "hub"} {
		if s, _ := f.Server(name); s.Err == nil || s.Conf != (Conf{}) {
			t.Errorf("%s = %+v, want a refusal and no values", name, s)
		}
	}
	if got := len(f.Accepted()); got != 1 {
		t.Errorf("Accepted holds %d servers, want srv alone", got)
	}
}

// TestFleetLeavesARefusedFileOutOfTheClashes: a bad file takes no slot from a good one.
func TestFleetLeavesARefusedFileOutOfTheClashes(t *testing.T) {
	t.Parallel()
	f := fleetOf(map[string]string{"srv": slotted("1"), "lab": Text("WS_SLOT", "1", "WS_PUBLIC_SSH_PORT", "0")})
	if srv, _ := f.Server("srv"); srv.Err != nil {
		t.Errorf("srv is refused: %v", srv.Err)
	}
}

func TestFleetRefusesEachRefusedServerInTheSiblingsWords(t *testing.T) {
	t.Parallel()
	f := fleetOf(map[string]string{"srv": Text("WS_SLOT", "999")})
	err := f.Refused()
	if want := "server srv: " + ServerPath(dirPath, "srv") + `: WS_SLOT="999"`; err == nil ||
		!strings.HasPrefix(err.Error(), want) || !strings.HasSuffix(err.Error(), ": fix its file, or ws macos servers remove srv") {
		t.Errorf("Refused = %v, want %q first and the hint last", err, want)
	}
	if fleetOf(map[string]string{"srv": slotted("0")}).Refused() != nil {
		t.Error("Refused names a server that nothing refuses")
	}
}

// Refused names the removal of a server only where remove takes it: a removal that leaves no
// refused server.
func TestFleetRefusedNamesTheRemovalsThatRun(t *testing.T) {
	t.Parallel()
	bad := Text("WS_SLOT", "999")
	for name, tc := range map[string]struct {
		files   map[string]string
		without string
		want    []string
	}{
		"the last server":             {map[string]string{"srv": bad}, "", []string{"srv"}},
		"one bad file":                {map[string]string{"srv": bad, "lab": slotted("1")}, "", []string{"srv"}},
		"two bad files":               {map[string]string{"srv": bad, "lab": bad, "hub": slotted("1")}, "", nil},
		"one bad file beside another": {map[string]string{"srv": bad, "lab": bad, "hub": slotted("1")}, "lab", nil},
		"a clash of two":              {map[string]string{"srv": slotted("1"), "lab": slotted("1")}, "", []string{"lab", "srv"}},
		"a clash of three":            {map[string]string{"srv": slotted("1"), "lab": slotted("1"), "hub": slotted("1")}, "", nil},
		"a clash and a bad file":      {map[string]string{"srv": slotted("1"), "lab": slotted("1"), "hub": bad}, "", nil},
	} {
		err := fleetOf(tc.files).Without(tc.without).Refused()
		if err == nil {
			t.Errorf("%s: Refused = nil, want a refusal", name)
			continue
		}
		var got []string
		for line := range strings.Lines(err.Error()) {
			if _, server, ok := strings.Cut(strings.TrimSpace(line), ", or ws macos servers remove "); ok {
				got = append(got, server)
			}
		}
		if !slices.Equal(got, tc.want) {
			t.Errorf("%s: Refused = %v, which names the removals of %q, want %q", name, err, got, tc.want)
		}
	}
}

func TestFleetWithoutTakesTheServersClashesAway(t *testing.T) {
	t.Parallel()
	f := fleetOf(map[string]string{"srv": slotted("1"), "lab": slotted("1")})
	if f.Refused() == nil {
		t.Fatal("two servers at one slot are accepted")
	}
	if err := f.Without("srv").Refused(); err != nil {
		t.Errorf("Without(srv).Refused = %v, want none", err)
	}
	if got := f.Names(); len(got) != 2 {
		t.Errorf("Without changed the fleet: %v", got)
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

// A refused server is found with its refusal, and another server's refused file stops no lookup.
func TestFleetLookupFindsAServerBesideARefusedOne(t *testing.T) {
	t.Parallel()
	f := fleetOf(map[string]string{"srv": slotted("0"), "bad": Text("WS_SLOT", "999")})
	for name, refused := range map[string]bool{"srv": false, "bad": true} {
		s, err := f.Lookup(name)
		if err != nil || s.Name != name || (s.Err != nil) != refused {
			t.Errorf("Lookup(%s) = %+v, %v; want the server, refused %t", name, s, err, refused)
		}
	}
}

func TestFleetLookupRefuses(t *testing.T) {
	t.Parallel()
	two := map[string]string{"srv": slotted("0"), "lab": slotted("1")}
	for name, tc := range map[string]struct {
		files     map[string]string
		arg, want string
	}{
		"a bad name":     {two, "Lab", "Lab is not a server's name: " + NameForm},
		"a path":         {two, "../srv", "../srv is not a server's name: " + NameForm},
		"a bad servers/": {map[string]string{"srv": "", "Abc": ""}, "srv", dirPath + "/Abc is not a server's name: " + NameForm},
		"no server":      {nil, "srv", "no server in " + dirPath + ": add one by ws macos servers add NAME"},
		"another name":   {two, "hub", "no server named hub in " + dirPath + ", which holds lab and srv"},
	} {
		if s, err := fleetOf(tc.files).Lookup(tc.arg); err == nil || err.Error() != tc.want {
			t.Errorf("%s: Lookup(%s) = %+v, %v; want %q", name, tc.arg, s, err, tc.want)
		}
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
		"a list first":        {"WS_PUBLIC_ADDRESS: [a]\nWS_SLOT: 6\n", 6},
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
		"WS_PUBLIC_SSH_PORT: x\nWS_SLOT: 16\n":                     `: WS_SLOT="16" is not a number from 0 to 15`,
		"WS_SLOT: 1\nWS_SLOT: 2\n":                                 ", line 2: WS_SLOT is set already, on line 1",
		"WS_SLOT:\nWS_SLOT: 2\n":                                   ", line 2: WS_SLOT is set already, on line 1",
		"WS_SLOT: 1\n" + way("a", "1") + "WS_PUBLIC_SSH_PORT: 2\n": ", line 4: WS_PUBLIC_SSH_PORT is set already, on line 3",
		"WS_SLOT: [3]\n":                                           ", line 1: WS_SLOT takes one value, not a list or a table",
		"WS_SLOT: 3\nWS_PUBLIC_ADDRESS: [a\n":                      ": not YAML: did not find expected ',' or ']'" + keyForm,
		"ws_slot: 3\n" + way("a", "1"):                             `, line 1: unknown key "ws_slot"`,
		"WS_PUBLIC_ADDRESS:\n  WS_SLOT: 3\n":                       ", line 1: WS_PUBLIC_ADDRESS takes one value, not a list or a table",
		"WS_SLOT: 3\n---\nWS_SLOT: 4\n":                            ": the file holds a second YAML document: keep the keys in one",
		"WS_SLOT=3\n":                                              ": " + noKeys,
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
