package daemon

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// The first directory stays first, one already held is not added again, and past 64 the oldest
// after the first goes.
func TestDirsKeepTheFirstAndCapAt64(t *testing.T) {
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
	if dirsText(dirs) > maxDirsText || dirs[0] != long(0) || dirs[len(dirs)-1] != long(39) {
		t.Errorf("%d directories in %d bytes", len(dirs), dirsText(dirs))
	}
}

// The record takes a new directory by one write, and a held one by none.
func TestRecordDirWritesOnlyANewDirectory(t *testing.T) {
	m := effecttest.NewMachine()
	m.Results[listCommand] = effecttest.Result{Out: family(t)}
	set := `incus config set a-1 user.ws.dirs=["/forks/a-1","/tmp","/src"]`
	m.Results[set] = effecttest.Result{}
	svc := service(t, m, &fakeListen{})
	for _, dir := range []string{"/tmp", "/src"} {
		if err := svc.recordDir(t.Context(), "a-1", dir); err != nil {
			t.Fatal(err)
		}
	}
	if n := slices.Index(m.Calls, "run "+set); n < 0 || slices.ContainsFunc(m.Calls[:n], func(c string) bool { return strings.Contains(c, "config set") }) {
		t.Errorf("calls = %q, want the one write of /src", m.Calls)
	}
}
