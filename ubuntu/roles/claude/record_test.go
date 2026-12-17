package claude

import (
	"strings"
	"testing"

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
	t.Parallel()
	m := forkMachine()
	if err := Record(m, strings.NewReader(startup(idOne, "/root/p", "startup")), ""); err != nil {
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

// Two hooks that start together both make the directory: the second takes the one there and still
// writes its record.
func TestRecordTakesADirectoryMadeByAnotherHook(t *testing.T) {
	t.Parallel()
	m := forkMachine()
	m.Dirs[SessionsDir] = 0o700
	if err := Record(m, strings.NewReader(startup(idOne, "/root/p", "startup")), ""); err != nil {
		t.Fatal(err)
	}
	if got := string(m.Files[SessionsDir+"/"+pHash+".json"]); !strings.Contains(got, idOne) {
		t.Errorf("record %q", got)
	}
}

// A clear starts another conversation in the directory, and the record follows it.
func TestRecordMovesAtAClear(t *testing.T) {
	t.Parallel()
	m := forkMachine()
	for _, in := range []string{startup(idOne, "/root/p", "startup"), startup(idTwo, "/root/p", "clear")} {
		if err := Record(m, strings.NewReader(in), ""); err != nil {
			t.Fatal(err)
		}
	}
	if got := string(m.Files[SessionsDir+"/"+pHash+".json"]); !strings.Contains(got, idTwo) || strings.Contains(got, idOne) {
		t.Errorf("record %q", got)
	}
}

// The cwd follows a cd, but `claude session` looks up the folder claude started in: a clear in a
// subfolder moves the record of the project.
func TestRecordKeysOnTheProjectDirectory(t *testing.T) {
	t.Parallel()
	m := forkMachine()
	if err := Record(m, strings.NewReader(startup(idTwo, "/root/p/sub", "clear")), "/root/p/"); err != nil {
		t.Fatal(err)
	}
	if got, want := string(m.Files[SessionsDir+"/"+pHash+".json"]), `{"fork":"ci-3","dir":"/root/p","id":"`+idTwo+"\"}\n"; got != want {
		t.Errorf("record %q, want %q", got, want)
	}
}

func TestRecordWithoutTheMarkWritesNothing(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	if err := Record(m, strings.NewReader(startup(idOne, "/root/p", "startup")), ""); err != nil {
		t.Fatal(err)
	}
	if len(m.Dirs) != 0 || len(m.Owners) != 0 {
		t.Errorf("wrote %v %v", m.Dirs, m.Owners)
	}
}

// An input of another form is an error and no write: the id becomes a file name.
func TestRecordRefusesABadInput(t *testing.T) {
	t.Parallel()
	for name, in := range map[string]string{
		"no JSON":      "not json",
		"another id":   startup("../../etc/passwd", "/root/p", "startup"),
		"relative dir": startup(idOne, "p", "startup"),
		"too long":     startup(idOne, "/root/"+strings.Repeat("p", hookInputMax), "startup"),
	} {
		m := forkMachine()
		if err := Record(m, strings.NewReader(in), ""); err == nil {
			t.Errorf("%s: no error", name)
		}
		if len(m.Dirs) != 0 || len(m.Owners) != 0 {
			t.Errorf("%s: wrote %v %v", name, m.Dirs, m.Owners)
		}
	}
}
