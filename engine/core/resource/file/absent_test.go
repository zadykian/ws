package file_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/effect/local"
	"github.com/zadykian/ws/engine/core/resource/file"
)

func TestAbsent(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Files["/srv/old"] = []byte("x")
	m.Results["rm -rf -- /srv/old"] = effecttest.Result{}
	if got := applyAll(t, file.Absent{M: m, Path: "/srv/old"}); !slices.Equal(got, []string{"remove /srv/old"}) {
		t.Errorf("plan = %q, want the removal", got)
	}
	if !slices.Contains(m.Calls, "root rm -rf -- /srv/old") {
		t.Errorf("calls = %q, want rm as root", m.Calls)
	}
	if got := applyAll(t, file.Absent{M: m, Path: "/srv/never"}); got != nil {
		t.Errorf("plan of a missing path = %q, want none", got)
	}
}

func TestAbsentRemovesALinkAndNeverItsTarget(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	target := filepath.Join(dir, "target")
	if err := os.WriteFile(target, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for name, to := range map[string]string{"live": target, "dangling": filepath.Join(dir, "none")} {
		link := filepath.Join(dir, name)
		if err := os.Symlink(to, link); err != nil {
			t.Fatal(err)
		}
		a := file.Absent{M: local.OSMachine{Sudo: []string{}}, Path: link}
		if got := applyAll(t, a); !slices.Equal(got, []string{"remove " + link}) {
			t.Errorf("%s: plan = %q, want the removal", name, got)
		}
		if _, err := os.Lstat(link); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s: the link stays: %v", name, err)
		}
		if again := applyAll(t, a); again != nil {
			t.Errorf("%s: second plan = %q, want none", name, again)
		}
	}
	if _, err := os.Stat(target); err != nil {
		t.Errorf("the target went with its link: %v", err)
	}
}

func TestLineAbsent(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Files["/f"] = []byte("a\nswap\nb\n/swapfile none swap sw 0 0\n")
	m.Modes["/f"] = 0o600
	l := file.Line{M: m, Path: "/f", Text: "swap", Match: `^/swapfile\b`, Absent: true}
	applyAll(t, l)
	if got := string(m.Files["/f"]); got != "a\nb\n" || m.Modes["/f"] != 0o600 {
		t.Errorf("file = %q, mode %o; want both lines gone, mode kept", got, m.Modes["/f"])
	}
	if again := applyAll(t, l); again != nil {
		t.Errorf("second plan = %q, want none", again)
	}
	if got := applyAll(t, file.Line{M: m, Path: "/missing", Text: "x", Absent: true}); got != nil {
		t.Errorf("plan of a missing file = %q, want none", got)
	}
}
