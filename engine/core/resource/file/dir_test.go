package file_test

import (
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/resource/file"
)

func TestDir(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	d := file.Dir{M: m, Path: "/srv/d", Mode: 0o750, UID: 1000, GID: 1000}
	if got := applyAll(t, d); len(got) != 1 || !strings.HasPrefix(got[0], "create directory /srv/d") {
		t.Errorf("first plan = %q, want a create", got)
	}
	if got := applyAll(t, d); got != nil {
		t.Errorf("second plan = %q, want none", got)
	}
	d.Mode = 0o700
	if got := applyAll(t, d); len(got) != 1 || !strings.HasPrefix(got[0], "set owner 1000:1000 and mode 700") {
		t.Errorf("mode plan = %q", got)
	}
	if m.Dirs["/srv/d"] != 0o700 {
		t.Errorf("mode = %o, want 700", m.Dirs["/srv/d"])
	}
}

func TestDirCreateOnlyLeavesAnExistingOne(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	d := file.Dir{M: m, Path: "/srv/d", Mode: 0o755, CreateOnly: true}
	if got := applyAll(t, d); len(got) != 1 {
		t.Errorf("first plan = %q, want a create", got)
	}
	m.Dirs["/srv/d"] = 0o700
	if got := applyAll(t, d); got != nil || m.Dirs["/srv/d"] != 0o700 {
		t.Errorf("second plan = %q, mode %o; want none and 700", got, m.Dirs["/srv/d"])
	}
}

// linkedDirs is a machine with a directory, a file, a link to the directory and a dangling link.
func linkedDirs() *effecttest.Machine {
	m := effecttest.NewMachine()
	m.Dirs["/srv/d"], m.Files["/srv/f"] = 0o700, nil
	m.Links["/srv/to-d"], m.Links["/srv/to-none"] = "/srv/d", "/nowhere"
	return m
}

func TestDirRefusesALinkAndAFile(t *testing.T) {
	t.Parallel()
	refused := map[string]string{
		"/srv/to-d":    "/srv/to-d is a link to /srv/d: replace it with the directory itself",
		"/srv/to-none": "/srv/to-none is a link to /nowhere: replace it with the directory itself",
		"/srv/f":       "/srv/f is not a directory: replace it with the directory itself",
	}
	for path, want := range refused {
		for _, only := range []bool{false, true} {
			if only && path == "/srv/to-d" {
				continue
			}
			m := linkedDirs()
			// The file has the directory's owner and mode, so its type alone is wrong.
			m.Modes["/srv/f"] = 0o755
			cs, err := file.Dir{M: m, Path: path, Mode: 0o755, CreateOnly: only}.Plan(t.Context())
			if err == nil || err.Error() != want || cs != nil {
				t.Errorf("plan of %s, CreateOnly %t = %v, %v; want %q", path, only, cs, err, want)
			}
		}
	}
}

func TestDirCreateOnlyTakesALinkToADirectory(t *testing.T) {
	t.Parallel()
	m := linkedDirs()
	if got := applyAll(t, file.Dir{M: m, Path: "/srv/to-d", Mode: 0o755, CreateOnly: true}); got != nil || m.Dirs["/srv/d"] != 0o700 {
		t.Errorf("plan = %q, the target's mode %o; want none and 700", got, m.Dirs["/srv/d"])
	}
}
