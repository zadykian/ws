package incus

import (
	"io/fs"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/resource"
)

// firstInstance is the place of the guest's instance in its chain, after its Docker, claude and
// history volumes.
const firstInstance = 3

// chainOf returns the parts of the i-th guest's chain among the guests' steps, which come after
// the directories' file and the directories.
func chainOf(t *testing.T, steps []resource.Resource, i int) []resource.Resource {
	t.Helper()
	if len(steps) < 3 {
		t.Fatalf("steps = %d, want the chains third", len(steps))
	}
	chains, ok := steps[2].(resource.AtOnce)
	if !ok || len(chains) <= i {
		t.Fatalf("steps[2] = %#v, want the guests' chains", steps[2])
	}
	return chains[i].Parts
}

// The file holds a line a guest of ws's, a stray too, as a stray keeps its sockets until its
// removal.
func TestGuestsWriteTheTmpfilesLineOfEachGuest(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Results["dpkg --print-architecture"] = effecttest.Result{Out: []byte("amd64\n")}
	held := strings.Replace(heldLab(), `{"name":"foreign","status":"Running","profiles":["default"]}`,
		`{"name":"old","status":"Running","profiles":["ws"],"config":{"user.ws.uid":"900003"}}`, 1)
	m.Results[guestList] = effecttest.Result{Out: []byte(held)}
	steps, err := Guests(t.Context(), m, labAndOther(t), release, &effecttest.Out{})
	if err != nil {
		t.Fatal(err)
	}
	changes, err := steps[0].Plan(t.Context())
	if err != nil || len(changes) != 1 {
		t.Fatalf("changes = %v, err = %v", changes, err)
	}
	if err := changes[0].Apply(t.Context()); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(m.Files[DirsConf])), "\n")
	want := []string{
		"d /run/ws/guests/lab 0710 0 900001 -",
		"d /run/ws/guests/old 0710 0 900003 -",
		"d /run/ws/guests/other 0710 0 900002 -",
	}
	if got := slices.DeleteFunc(lines, func(l string) bool { return strings.HasPrefix(l, "#") }); !slices.Equal(got, want) {
		t.Errorf("the file's lines = %q, want %q", got, want)
	}
	if _, ok := steps[1].(Dirs); !ok {
		t.Errorf("steps[1] = %T, want the directories after their file", steps[1])
	}
}

func TestDirsAreCreatedByTmpfilesWhereAModeOrAnOwnerDiffers(t *testing.T) {
	t.Parallel()
	dirs := Dirs{Guests: []GuestDir{{Name: "lab", ID: 900001}, {Name: "other", ID: 900002}}}
	for _, tc := range []struct {
		name  string
		mode  fs.FileMode
		owner [2]int
		due   bool
	}{
		{"as tmpfiles leaves them", 0o710, [2]int{0, 900001}, false},
		{"a socket's 0700", 0o700, [2]int{0, 900001}, true},
		{"root's group", 0o710, [2]int{0, 0}, true},
		{"another owner", 0o710, [2]int{900001, 900001}, true},
	} {
		m := effecttest.NewMachine()
		m.Results["systemd-tmpfiles --create "+DirsConf] = effecttest.Result{}
		m.Dirs["/run/ws/guests/other"], m.Owners["/run/ws/guests/other"] = 0o710, [2]int{0, 900002}
		m.Dirs["/run/ws/guests/lab"], m.Owners["/run/ws/guests/lab"] = tc.mode, tc.owner
		dirs.M = m
		changes, err := dirs.Plan(t.Context())
		if err != nil || (len(changes) == 1) != tc.due {
			t.Fatalf("%s: changes = %v, err = %v, want due %t", tc.name, changes, err, tc.due)
		}
		if !tc.due {
			continue
		}
		if got := changes[0].String(); got != "set the directory /run/ws/guests/lab by systemd-tmpfiles --create "+DirsConf {
			t.Errorf("%s: change = %q", tc.name, got)
		}
		if err := changes[0].Apply(t.Context()); err != nil {
			t.Errorf("%s: apply = %v", tc.name, err)
		}
	}
}

func TestAMissingDirIsDue(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	changes, err := Dirs{M: m, Guests: []GuestDir{{Name: "lab", ID: 900001}}}.Plan(t.Context())
	if err != nil || len(changes) != 1 {
		t.Fatalf("changes = %v, err = %v", changes, err)
	}
}

// systemd-tmpfiles leaves both with a warning and exits 0, so no run would ever mend them.
func TestDirsRefuseALinkAndAFile(t *testing.T) {
	t.Parallel()
	const dir = "/run/ws/guests/lab"
	link, regular := effecttest.NewMachine(), effecttest.NewMachine()
	link.Dirs["/srv/target"], link.Owners["/srv/target"], link.Links[dir] = 0o710, [2]int{0, 900001}, "/srv/target"
	regular.Files[dir], regular.Modes[dir], regular.Owners[dir] = nil, 0o710, [2]int{0, 900001}
	for want, m := range map[string]*effecttest.Machine{
		dir + " is a link to /srv/target: replace it with the directory itself": link,
		dir + " is not a directory: replace it with the directory itself":       regular,
	} {
		// The first guest's directory is missing, and its change waits for the refusal too.
		guests := []GuestDir{{Name: "due", ID: 900002}, {Name: "lab", ID: 900001}}
		changes, err := Dirs{M: m, Guests: guests}.Plan(t.Context())
		if err == nil || err.Error() != want || changes != nil {
			t.Errorf("changes = %v, err = %v, want %q", changes, err, want)
		}
	}
}

func TestRemoveDirTakesTheGuestsLineAndDirectoryAway(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Files[DirsConf] = []byte("# Written by github.com/zadykian/ws\nd /run/ws/guests/lab 0710 0 900001 -\nd /run/ws/guests/old 0710 0 900002 -\n")
	m.Dirs["/run/ws/guests/old"] = 0o710
	m.Files["/run/ws/guests/old/ssh-agent.sock"] = nil
	if err := RemoveDir(t.Context(), m, "old"); err != nil {
		t.Fatal(err)
	}
	if got := string(m.Files[DirsConf]); got != "# Written by github.com/zadykian/ws\nd /run/ws/guests/lab 0710 0 900001 -\n" {
		t.Errorf("the file = %q, want lab's line alone", got)
	}
	_, sock := m.Files["/run/ws/guests/old/ssh-agent.sock"]
	if _, ok := m.Dirs["/run/ws/guests/old"]; ok || sock {
		t.Errorf("the directory of old stays: %v", m.Dirs)
	}
}

func TestRemoveDirWithNoFileRemovesTheDirectoryAlone(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Dirs["/run/ws/guests/old"] = 0o710
	if err := RemoveDir(t.Context(), m, "old"); err != nil {
		t.Fatal(err)
	}
	if _, ok := m.Files[DirsConf]; ok {
		t.Errorf("RemoveDir wrote %s where there was none", DirsConf)
	}
	if _, ok := m.Dirs["/run/ws/guests/old"]; ok {
		t.Errorf("the directory of old stays")
	}
}

func TestDirLeftFindsTheDirectoryOrItsLine(t *testing.T) {
	t.Parallel()
	const lab, old = "d /run/ws/guests/lab 0710 0 900001 -\n", "d /run/ws/guests/old 0710 0 900002 -\n"
	for _, tc := range []struct {
		name, text string
		dir, want  bool
	}{
		{"both", lab + old, true, true},
		{"the line, as after a boot", lab + old, false, true},
		{"the directory, as after a failed removal", lab, true, true},
		{"neither", lab, false, false},
	} {
		m := effecttest.NewMachine()
		m.Files[DirsConf] = []byte(tc.text)
		if tc.dir {
			m.Dirs["/run/ws/guests/old"] = 0o710
		}
		if got, err := DirLeft(m, "old"); err != nil || got != tc.want {
			t.Errorf("%s: DirLeft = %v, %v, want %v", tc.name, got, err, tc.want)
		}
	}
	if got, err := DirLeft(effecttest.NewMachine(), "old"); err != nil || got {
		t.Errorf("no file: DirLeft = %v, %v, want nothing left", got, err)
	}
}
