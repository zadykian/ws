package values

import (
	"errors"
	"strings"
	"testing"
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
	slot := Text("WS_SLOT", "1")
	f := fleetOf(map[string]string{"ws": Text("WS_SLOT", "0"), "box": slot, "lab": slot, "bad": Text("WS_SLOT", "999")})
	if got, want := strings.Join(f.Names(), " "), "bad box lab ws"; got != want {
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
	if bad, _ := f.Server("bad"); bad.Err == nil || bad.Conf.Target != "" {
		t.Errorf("bad = %+v, want a refusal and no values", bad)
	}
	if got := len(f.Accepted()); got != 1 {
		t.Errorf("Accepted holds %d servers, want ws alone", got)
	}
}

// TestFleetLeavesARefusedFileOutOfTheClashes: a bad file takes no slot from a good one.
func TestFleetLeavesARefusedFileOutOfTheClashes(t *testing.T) {
	t.Parallel()
	f := fleetOf(map[string]string{"ws": Text("WS_SLOT", "1"), "lab": Text("WS_SLOT", "1", "WS_PUBLIC_SSH_PORT", "0")})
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
	if fleetOf(map[string]string{"ws": ""}).Refused() != nil {
		t.Error("Refused names a server that nothing refuses")
	}
}

func TestFleetWithoutTakesTheServersClashesAway(t *testing.T) {
	t.Parallel()
	f := fleetOf(map[string]string{"ws": Text("WS_SLOT", "1"), "lab": Text("WS_SLOT", "1")})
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
	m.Files[ServerPath(dirPath, "ws")] = []byte(Text("WS_TARGET", "cloud", "WS_PUBLIC_ADDRESS", "r.example", "WS_PUBLIC_SSH_PORT", "22"))
	c, err := ReadFleet(m, dirPath).Load("ws")
	if err != nil || c.Target != "cloud" {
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

// Lines gives a refused file's values all the same: whole where its pairs alone are refused, and
// the lines that pass where a line is refused.
func TestFleetKeepsTheLinesOfARefusedFile(t *testing.T) {
	t.Parallel()
	m := machineWith("pair", "line", "yaml")
	m.Files[ServerPath(dirPath, "pair")] = []byte(Text("WS_SLOT", "1", "WS_PUBLIC_ADDRESS", "a.test"))
	m.Files[ServerPath(dirPath, "line")] = []byte(Text("WS_SLOT", "2", "WS_PUBLIC_SSH_PORT", "x"))
	m.Files[ServerPath(dirPath, "yaml")] = []byte("WS_SLOT: [3\n")
	f := ReadFleet(m, dirPath)
	for name, want := range map[string]struct {
		slot, address string
		whole         bool
	}{"pair": {"1", "a.test", true}, "line": {"2", "", false}, "yaml": {"0", "", false}} {
		s, _ := f.Server(name)
		c, whole := s.Lines()
		if s.Err == nil || s.Conf.Slot != "" || c.Slot != want.slot || c.PublicAddress != want.address || whole != want.whole {
			t.Errorf("%s: Err = %v, Conf.Slot = %q, Lines = %+v, %t; want a refusal, no Conf and %+v", name, s.Err,
				s.Conf.Slot, c, whole, want)
		}
	}
}
