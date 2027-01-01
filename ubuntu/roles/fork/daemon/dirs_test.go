package daemon

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// The first directory stays first, one already held is not added again, and past 64 the oldest
// after the first goes.
func TestDirsKeepTheFirstAndCapAt64(t *testing.T) {
	t.Parallel()
	if got := withDir([]string{"/a", "/b"}, "/a"); !slices.Equal(got, []string{"/a", "/b"}) {
		t.Errorf("a held directory: %q", got)
	}
	if got := withDir([]string{"/a"}, ""); !slices.Equal(got, []string{"/a"}) {
		t.Errorf("no directory: %q", got)
	}
	var dirs []string
	for i := range maxDirs + 3 {
		dirs = withDir(dirs, fmt.Sprintf("/d%d", i))
	}
	if len(dirs) != maxDirs || dirs[0] != "/d0" || dirs[1] != "/d4" || dirs[maxDirs-1] != fmt.Sprintf("/d%d", maxDirs+2) {
		t.Errorf("dirs = %d: %q ... %q", len(dirs), dirs[:2], dirs[len(dirs)-1])
	}
	// Long directories fill the text before the count.
	long := func(i int) string { return "/" + strings.Repeat("x", 4000) + fmt.Sprint(i) }
	dirs = nil
	for i := range 40 {
		dirs = withDir(dirs, long(i))
	}
	if dirsJSONLen(dirs) > maxDirsJSONLen || dirs[0] != long(0) || dirs[len(dirs)-1] != long(39) {
		t.Errorf("%d directories in %d bytes", len(dirs), dirsJSONLen(dirs))
	}
}

// The record takes a new directory by one write, which notes whether it sits in a repository: one
// that is gone stays unnoted. A held and noted directory takes no write.
func TestRecordDirNotesWhereADirectorySits(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Results[listCommand] = effecttest.Result{Out: incusList(t, held{name: "a", id: 900001}, held{name: "a-2", id: 900004, parent: "a"})}
	m.Results[gitLine("/src", "rev-parse", "--show-toplevel")] = effecttest.Result{Out: []byte("/src\n")}
	gitExits(m, "/tmp", gitNoRepo, "fatal: not a git repository (or any of the parent directories): .git\n")
	gitExits(m, "/gone", gitNoRepo, "fatal: cannot change to '/gone': No such file or directory\n")
	svc := service(t, m, &fakeListen{})
	for dir, note := range map[string]string{"/src": `{"/src":true}`, "/tmp": `{"/tmp":false}`, "/gone": `{}`} {
		set := "incus config set a-2 user.ws.dirs=[\"" + dir + "\"] user.ws.inrepo=" + note
		m.Results[set] = effecttest.Result{}
		if err := svc.recordDir(t.Context(), "a-2", dir); err != nil {
			t.Fatal(err)
		}
	}
	m.Calls = nil
	m.Results[listCommand] = effecttest.Result{Out: incusList(t, held{name: "a", id: 900001},
		held{name: "a-2", id: 900004, parent: "a", dirs: []string{"/src"}, inRepo: map[string]bool{"/src": true}})}
	if err := svc.recordDir(t.Context(), "a-2", "/src"); err != nil || len(m.Calls) != 1 {
		t.Errorf("a noted directory: %v, calls %q, want the list alone", err, m.Calls)
	}
}

// gitLine is the command line of git in the fork a-2, on the repository at dir.
func gitLine(dir string, args ...string) string { return gitIn("a-2", dir, args...) }

// gitIn is the command line of git in the fork name, on the repository at dir.
func gitIn(name, dir string, args ...string) string {
	return "incus exec " + name + " -- env LC_ALL=C git -c safe.directory=* -c core.fsmonitor=false --no-optional-locks -C " + dir + " " + strings.Join(args, " ")
}

// gitExits answers a-2's git rev-parse at dir with exit, and with msg on its standard error.
func gitExits(m *effecttest.Machine, dir string, exit int, msg string) {
	if m.Streamers == nil {
		m.Streamers = map[string]effecttest.Streamer{}
	}
	m.Streamers[gitLine(dir, "rev-parse", "--show-toplevel")] = func(_ context.Context, spec effect.StreamSpec) (int, error) {
		_, err := io.WriteString(spec.Stderr, msg)
		return exit, err
	}
}
