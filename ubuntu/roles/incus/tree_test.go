package incus

import (
	"archive/tar"
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/internal/setup"
	"github.com/zadykian/ws/ubuntu/values"
)

// release is the version of a host's ws that names a release, so its guests take no tree.
const release = "v1.0.0"

const lsFiles = "git -C /opt/ws ls-files -z -co --exclude-standard --exclude=mise.local.toml"

// hostTree is a host's checkout: a file, a script, a link and a file that git tracks and the tree
// lost, below two directories.
func hostTree() *effecttest.Machine {
	m := effecttest.NewMachine()
	m.Results[lsFiles] = effecttest.Result{Out: []byte("mise.toml\x00ubuntu/guest/run.sh\x00ubuntu/guest/conf.d\x00gone.txt\x00")}
	m.Dirs["/opt/ws"], m.Dirs["/opt/ws/.git"] = 0o755, 0o755
	m.Files["/opt/ws/mise.toml"] = []byte("[settings]\n")
	m.Files["/opt/ws/ubuntu/guest/run.sh"] = []byte("#!/bin/sh\n")
	m.Modes["/opt/ws/ubuntu/guest/run.sh"] = 0o755
	m.Links["/opt/ws/ubuntu/guest/conf.d"] = "../roles"
	m.Dirs["/opt/ws/ubuntu"] = 0o755
	m.Dirs["/opt/ws/ubuntu/guest"] = 0o750
	m.Results[guestList] = effecttest.Result{Out: []byte(runningLab)}
	return m
}

// hostManifest is hostTree as the guest lists a tree alike.
func hostManifest() map[string]string {
	return map[string]string{
		"mise.toml":           fmt.Sprintf("f 644 %x", sha256.Sum256([]byte("[settings]\n"))),
		"ubuntu":              "d 755",
		"ubuntu/guest":        "d 750",
		"ubuntu/guest/run.sh": fmt.Sprintf("f 755 %x", sha256.Sum256([]byte("#!/bin/sh\n"))),
		"ubuntu/guest/conf.d": "l ../roles",
	}
}

func listKey() string { return key(inLab(listScript, listProgram, "/opt/ws")) }

func listed(t *testing.T, tree map[string]string) effecttest.Result {
	out, err := json.Marshal(tree)
	if err != nil {
		t.Fatal(err)
	}
	return effecttest.Result{Out: out}
}

func TestTheHostsTreeIsWhatGitListsWithTheDirectoriesAboveIt(t *testing.T) {
	t.Parallel()
	m := hostTree()
	tree, err := Tree{M: m, Guest: "lab", Dir: "/opt/ws"}.host(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for p, e := range tree {
		got[p] = e.String()
	}
	if want := hostManifest(); fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("manifest = %v\nwant %v", got, want)
	}
}

func TestATreeThatTheGuestHoldsAlikeIsNotPushed(t *testing.T) {
	t.Parallel()
	m := hostTree()
	m.Results[listKey()] = listed(t, hostManifest())
	if changes, err := (Tree{M: m, Guest: "lab", Dir: "/opt/ws"}).Plan(t.Context()); err != nil || len(changes) != 0 {
		t.Errorf("changes = %v, err = %v, want none", changes, err)
	}
}

// The listing of a tree of ws's size passes the cap that each other answer keeps.
func TestAListingPastTheCapOfAnAnswerStillReads(t *testing.T) {
	t.Parallel()
	m := hostTree()
	have := hostManifest()
	for i := range 3000 {
		have[fmt.Sprintf("extra/%d", i)] = fmt.Sprintf("f 644 %064d", i)
	}
	m.Results[listKey()] = listed(t, have)
	if n := len(m.Results[listKey()].Out); n <= outputCap {
		t.Fatalf("a listing of %d bytes, want it past %d", n, outputCap)
	}
	changes, err := Tree{M: m, Guest: "lab", Dir: "/opt/ws"}.Plan(t.Context())
	if err != nil || len(changes) != 1 || !strings.Contains(changes[0].String(), "3000 of its paths differ") {
		t.Errorf("changes = %v, err = %v, want 3000 paths that differ", changes, err)
	}
}

// entries reads the tarball that the push sent, by name, with the link's target as its body.
func entries(t *testing.T, tarball string) map[string]*tar.Header {
	got := map[string]*tar.Header{}
	r := tar.NewReader(strings.NewReader(tarball))
	for {
		h, err := r.Next()
		if errors.Is(err, io.EOF) {
			return got
		}
		if err != nil {
			t.Fatal(err)
		}
		got[h.Name] = h
	}
}

func TestAChangedOrExtraPathPushesTheWholeTreeAsRoots(t *testing.T) {
	t.Parallel()
	m := hostTree()
	have := hostManifest()
	have["mise.toml"] = "f 644 00"
	have["mise.local.toml"] = "f 644 00"
	m.Results[listKey()] = listed(t, have)
	sent := pushedTo(m, inLab(setup.SwapScript, "/opt/ws", pushFlags))
	changes, err := Tree{M: m, Guest: "lab", Dir: "/opt/ws"}.Plan(t.Context())
	if err != nil || len(changes) != 1 {
		t.Fatalf("changes = %v, err = %v", changes, err)
	}
	if got := changes[0].String(); got != "push the host's tree /opt/ws to the guest lab, where 2 of its paths differ" {
		t.Errorf("change = %q", got)
	}
	if err := changes[0].Apply(t.Context()); err != nil {
		t.Fatal(err)
	}
	got := entries(t, (*sent)[0])
	want := map[string]struct {
		flag byte
		mode int64
		link string
	}{
		"mise.toml": {tar.TypeReg, 0o644, ""}, "ubuntu/": {tar.TypeDir, 0o755, ""}, "ubuntu/guest/": {tar.TypeDir, 0o750, ""},
		"ubuntu/guest/run.sh": {tar.TypeReg, 0o755, ""}, "ubuntu/guest/conf.d": {tar.TypeSymlink, 0o777, "../roles"},
	}
	if len(got) != len(want) {
		t.Errorf("the tarball holds %d entries, want %d", len(got), len(want))
	}
	for name, w := range want {
		h := got[name]
		if h == nil || h.Typeflag != w.flag || h.Mode != w.mode || h.Linkname != w.link || h.Uid != 0 || h.Gid != 0 {
			t.Errorf("%s = %+v, want type %c, mode %o, link %q, root's", name, h, w.flag, w.mode, w.link)
		}
	}
}

func TestAGuestThatHoldsNoTreeOrDoesNotRunIsPushed(t *testing.T) {
	t.Parallel()
	m := hostTree()
	m.Results[listKey()] = effecttest.Result{Err: exit(missing)}
	if changes, err := (Tree{M: m, Guest: "lab", Dir: "/opt/ws"}).Plan(t.Context()); err != nil || len(changes) != 1 {
		t.Errorf("no tree: changes = %v, err = %v, want the push", changes, err)
	}
	m.Results[guestList] = effecttest.Result{Out: []byte(`[{"name":"lab","status":"Stopped"}]`)}
	if changes, err := (Tree{M: m, Guest: "lab", Dir: "/opt/ws"}).Plan(t.Context()); err != nil || len(changes) != 1 {
		t.Errorf("stopped: changes = %v, err = %v, want the push", changes, err)
	}
}

func TestAHostsTreeThatGitCannotListFailsThePlan(t *testing.T) {
	t.Parallel()
	m := hostTree()
	m.Results[lsFiles] = effecttest.Result{Err: errors.New("fatal: not a git repository")}
	_, err := Tree{M: m, Guest: "lab", Dir: "/opt/ws"}.Plan(t.Context())
	if err == nil || !strings.Contains(err.Error(), "git cannot list the host's tree /opt/ws") {
		t.Errorf("err = %v, want git's failure named", err)
	}
	m = effecttest.NewMachine()
	_, err = Tree{M: m, Guest: "lab", Dir: "/opt/ws"}.Plan(t.Context())
	if err == nil || !strings.Contains(err.Error(), "the host holds no tree in /opt/ws") {
		t.Errorf("err = %v, want the missing tree named", err)
	}
}

// A release's ws unpacked the host's tree, which holds no .git. A build of no release then sets
// the host up in place, and its guests take that tree whole, less a trial's file and the caches.
func TestAnUnpackedTreeGoesToTheGuestWithNoGit(t *testing.T) {
	t.Parallel()
	m := hostTree()
	delete(m.Dirs, "/opt/ws/.git")
	delete(m.Results, lsFiles)
	m.Files["/opt/ws/mise.local.toml"] = []byte("# a trial\n")
	m.Files["/opt/ws/ubuntu/guest/mise.local.toml"] = []byte("# a trial\n")
	m.Dirs["/opt/ws/.cache"], m.Dirs["/opt/ws/ubuntu/__pycache__"] = 0o755, 0o755
	m.Files["/opt/ws/.cache/tools/go/bin/go"], m.Files["/opt/ws/ubuntu/__pycache__/a.pyc"] = []byte("go"), []byte("pyc")
	tree, err := Tree{M: m, Guest: "lab", Dir: "/opt/ws"}.host(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	got := setup.Lines{}
	for p, e := range tree {
		got[p] = e.String()
	}
	if want := setup.Lines(hostManifest()); want.Differ(got) != 0 {
		t.Errorf("manifest = %v\nwant %v", got, want)
	}
	if i := slices.IndexFunc(m.Calls, func(c string) bool { return strings.HasPrefix(c, "run git") || strings.Contains(c, "cache") }); i >= 0 {
		t.Errorf("the listing ran %q, want no git in a tree with no .git, and no read of a cache", m.Calls[i])
	}
}

// TestTheGuestListsATreeAsTheHostDoes runs listProgram on a tree of the test's own, as a guest's
// python3 does, and compares its manifest with the host's of the same files.
func TestTheGuestListsATreeAsTheHostDoes(t *testing.T) {
	t.Parallel()
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("no python3 to run the guest's program")
	}
	dir := t.TempDir()
	for _, d := range []struct {
		name string
		mode os.FileMode
	}{{"ubuntu", 0o755}, {"ubuntu/guest", 0o750}} {
		if err := os.Mkdir(filepath.Join(dir, d.name), d.mode); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(filepath.Join(dir, d.name), d.mode); err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range []struct {
		name, body string
		mode       os.FileMode
	}{{"mise.toml", "[settings]\n", 0o644}, {"ubuntu/guest/run.sh", "#!/bin/sh\n", 0o755}} {
		if err := os.WriteFile(filepath.Join(dir, f.name), []byte(f.body), f.mode); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(filepath.Join(dir, f.name), f.mode); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("../roles", filepath.Join(dir, "ubuntu/guest/conf.d")); err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), python, "-I", "-c", listProgram, dir) //nolint:gosec // python3 from PATH runs the guest's own program
	cmd.Env = []string{}
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	var have map[string]string
	if err := json.Unmarshal(bytes.TrimSpace(out), &have); err != nil {
		t.Fatal(err)
	}
	want, err := Tree{M: hostTree(), Guest: "lab", Dir: "/opt/ws"}.host(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if n := differing(want, have); n != 0 {
		t.Errorf("%d paths differ: the guest lists %v", n, have)
	}
}

// The tree goes, and the setup runs in place, where the host's ws names no release. A release's
// ws checks its own tag out in the guest.
func TestAGuestTakesTheHostsTreeWhereItsWsNamesNoRelease(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	for version, inPlace := range map[string]bool{release: false, "v1.0.0-rc.2": false, "devel": true, "v1.0.1-0.20261129-abcdef": true} {
		steps := SetUp(m, values.Guest{Name: "lab"}, version, false, &effecttest.Out{})
		trees, setups := 0, 0
		for _, s := range steps {
			switch s := s.(type) {
			case Tree:
				if setups > 0 {
					t.Errorf("%s: the tree goes after the setup", version)
				}
				trees++
				if s.Dir != "/opt/ws" || s.Guest != "lab" {
					t.Errorf("%s: tree = %+v", version, s)
				}
			case Setup:
				setups++
				if s.InPlace != inPlace {
					t.Errorf("%s: InPlace = %v, want %v", version, s.InPlace, inPlace)
				}
			}
		}
		if want := map[bool]int{true: 1}[inPlace]; trees != want || setups != 1 {
			t.Errorf("%s: %d trees and %d setups, want %d and 1", version, trees, setups, want)
		}
	}
}
