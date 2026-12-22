package file_test

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/effect/local"
	"github.com/zadykian/ws/engine/core/resource/file"
)

func TestOwnedSetsTheOwnerAndTheMode(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		mode  fs.FileMode
		owner [2]int
		due   bool
	}{
		"as it should be": {0o640, [2]int{0, 107}, false},
		"another mode":    {0o644, [2]int{0, 107}, true},
		"another user":    {0o640, [2]int{1000, 107}, true},
		"another group":   {0o640, [2]int{0, 0}, true},
	} {
		m := effecttest.NewMachine()
		m.Files["/srv/f"], m.Modes["/srv/f"], m.Owners["/srv/f"] = nil, tc.mode, tc.owner
		var want []string
		if tc.due {
			want = []string{"set owner 0:107 and mode 640 of /srv/f"}
		}
		o := file.Owned{M: m, Path: "/srv/f", GID: 107, Mode: 0o640}
		if got := applyAll(t, o); !slices.Equal(got, want) {
			t.Errorf("%s: plan = %q, want %q", name, got, want)
		}
		if again := applyAll(t, o); again != nil {
			t.Errorf("%s: second plan = %q, want none", name, again)
		}
	}
}

func TestOwnedRefusesALinkAndAnotherType(t *testing.T) {
	t.Parallel()
	for path, want := range map[string]string{
		"/srv/to-file": "/srv/to-file is a link to /srv/f: replace it with the file itself",
		"/srv/to-none": "/srv/to-none is a link to /nowhere: replace it with the file itself",
		"/srv/d":       "/srv/d is not a regular file: replace it with the file itself",
	} {
		m := effecttest.NewMachine()
		m.Files["/srv/f"], m.Dirs["/srv/d"] = nil, 0o644
		m.Links["/srv/to-file"], m.Links["/srv/to-none"] = "/srv/f", "/nowhere"
		if _, err := (file.Owned{M: m, Path: path, Mode: 0o644}).Plan(t.Context()); err == nil || err.Error() != want {
			t.Errorf("plan of %s = %v, want %q", path, err, want)
		}
	}
}

func TestOwnedReportsAMissingPath(t *testing.T) {
	t.Parallel()
	under := filepath.Join(t.TempDir(), "f")
	if err := os.WriteFile(under, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{under + "-gone", under + "/below"} {
		if _, err := (file.Owned{M: local.OSMachine{}, Path: path}).Plan(t.Context()); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("plan of %s = %v, want it missing", path, err)
		}
	}
}

// deniedReads is a machine whose user may not read the path. RootAttrs names the fix.
type deniedReads struct{ *effecttest.Machine }

func (deniedReads) Stat(path string) (effect.Info, error) {
	return effect.Info{}, &fs.PathError{Op: "stat", Path: path, Err: fs.ErrPermission}
}

func (deniedReads) RootAttrs(string) (effect.Attrs, error) {
	return effect.Attrs{}, fmt.Errorf("run it as root: %w", fs.ErrPermission)
}

func TestOwnedNamesTheFixOfADeniedRead(t *testing.T) {
	t.Parallel()
	_, err := file.Owned{M: deniedReads{effecttest.NewMachine()}, Path: "/srv/f"}.Plan(context.Background())
	if err == nil || !strings.Contains(err.Error(), "run it as root") {
		t.Errorf("plan = %v, want the read's fix", err)
	}
}
