package claude

import (
	"io/fs"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/handles"
)

const (
	idOne = "0b1c2d3e-4f50-4a6b-8c7d-9e0f1a2b3c4d"
	idTwo = "5f6a7b8c-9d0e-4f1a-8b2c-3d4e5f6a7b8c"
	// pHash is 16 hex of the SHA-256 of /root/p.
	pHash = "2ba8a1832821dd7e"
)

func startup(id, dir, source string) string {
	return `{"session_id":"` + id + `","cwd":"` + dir + `","hook_event_name":"SessionStart","source":"` + source + `"}`
}

func forkMachine() *effecttest.Machine {
	m := effecttest.NewMachine()
	m.Files[handles.ForkMark] = []byte("ci-3\n")
	return m
}

// A fork's hook writes its own record of the directory: root's, owner only, in a directory of the same.
func TestRecordWritesTheForksRecord(t *testing.T) {
	m := forkMachine()
	if err := Record(m, strings.NewReader(startup(idOne, "/root/p", "startup"))); err != nil {
		t.Fatal(err)
	}
	path := SessionsDir + "/" + pHash + ".json"
	if got, want := string(m.Files[path]), `{"fork":"ci-3","dir":"/root/p","id":"`+idOne+"\"}\n"; got != want {
		t.Errorf("record %q, want %q", got, want)
	}
	if m.Modes[path] != 0o600 || m.Owners[path] != [2]int{0, 0} || m.Dirs[SessionsDir] != 0o700 {
		t.Errorf("mode %o owner %v dir %o", m.Modes[path], m.Owners[path], m.Dirs[SessionsDir])
	}
}

// lateMachine finds no record directory at a look, as a hook does whose directory a second hook
// makes between the look and the mkdir.
type lateMachine struct{ *effecttest.Machine }

func (l lateMachine) Stat(path string) (effect.Info, error) {
	if path == SessionsDir {
		return effect.Info{}, fs.ErrNotExist
	}
	return l.Machine.Stat(path)
}

// A hook that finds the directory made by one that started with it still writes its record.
func TestRecordTakesADirectoryMadeByAnotherHook(t *testing.T) {
	m := forkMachine()
	m.Dirs[SessionsDir] = 0o700
	if err := Record(lateMachine{m}, strings.NewReader(startup(idOne, "/root/p", "startup"))); err != nil {
		t.Fatal(err)
	}
	if got := string(m.Files[SessionsDir+"/"+pHash+".json"]); !strings.Contains(got, idOne) {
		t.Errorf("record %q", got)
	}
}

// A clear starts another conversation in the directory, and the record follows it.
func TestRecordMovesAtAClear(t *testing.T) {
	m := forkMachine()
	for _, in := range []string{startup(idOne, "/root/p", "startup"), startup(idTwo, "/root/p", "clear")} {
		if err := Record(m, strings.NewReader(in)); err != nil {
			t.Fatal(err)
		}
	}
	if got := string(m.Files[SessionsDir+"/"+pHash+".json"]); !strings.Contains(got, idTwo) || strings.Contains(got, idOne) {
		t.Errorf("record %q", got)
	}
}

func TestRecordWithoutTheMarkWritesNothing(t *testing.T) {
	m := effecttest.NewMachine()
	if err := Record(m, strings.NewReader(startup(idOne, "/root/p", "startup"))); err != nil {
		t.Fatal(err)
	}
	if len(m.Dirs) != 0 || len(m.Owners) != 0 {
		t.Errorf("wrote %v %v", m.Dirs, m.Owners)
	}
}

// An input of another form is an error and no write: the id becomes a file name.
func TestRecordRefusesABadInput(t *testing.T) {
	for name, in := range map[string]string{
		"no JSON":      "not json",
		"another id":   startup("../../etc/passwd", "/root/p", "startup"),
		"relative dir": startup(idOne, "p", "startup"),
		"too long":     startup(idOne, "/root/"+strings.Repeat("p", hookInputMax), "startup"),
	} {
		m := forkMachine()
		if err := Record(m, strings.NewReader(in)); err == nil {
			t.Errorf("%s: no error", name)
		}
		if len(m.Dirs) != 0 || len(m.Owners) != 0 {
			t.Errorf("%s: wrote %v %v", name, m.Dirs, m.Owners)
		}
	}
}
