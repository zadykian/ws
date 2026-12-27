package setup_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/effect/local"
	"github.com/zadykian/ws/internal/setup"
	"github.com/zadykian/ws/internal/setup/setuptest"
)

// older is the tree of the tests' release, and newer that of the one after it.
var (
	older = map[string]string{"mise.toml": "# v1.2.3\n", "ubuntu/guest/mise.toml": "# guest\n"}
	newer = map[string]string{"mise.toml": "# v1.3.0\n", "macos/mise.toml": "# mac\n"}
)

// treeOf returns the tree of files in a directory of the test's own, which the real machine and
// the real tar unpack.
func treeOf(t *testing.T, files map[string]string) setup.Tree {
	dir := filepath.Join(t.TempDir(), "ws")
	return setup.Tree{M: local.OSMachine{Sudo: []string{}}, Dir: dir, Archive: setuptest.Tree(files), Tag: "v1.2.3"}
}

// apply plans the tree and applies its changes, and returns what it planned.
func apply(t *testing.T, tree setup.Tree) []string {
	changes, err := tree.Plan(t.Context())
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	var planned []string
	for _, change := range changes {
		planned = append(planned, change.String())
		if err := change.Apply(t.Context()); err != nil {
			t.Fatalf("apply: %v", err)
		}
	}
	return planned
}

// moves returns what Moves reports of the tree, which no test here takes an error from.
func moves(t *testing.T, tree setup.Tree) bool {
	got, err := tree.Moves()
	if err != nil {
		t.Fatalf("Moves(): %v", err)
	}
	return got
}

// read returns the file of the tree, or "" for a missing one.
func read(t *testing.T, tree setup.Tree, name string) string {
	body, err := os.ReadFile(filepath.Join(tree.Dir, name)) //nolint:gosec // the test's own directory
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return string(body)
}

func TestTreeFirstRunThenAPlanFindsNoChange(t *testing.T) {
	t.Parallel()
	tree := treeOf(t, older)
	if got, want := apply(t, tree), "unpack the tree of v1.2.3 into "+tree.Dir; len(got) != 1 || got[0] != want {
		t.Fatalf("the first run planned %q, want %q", got, want)
	}
	if got := read(t, tree, "ubuntu/guest/mise.toml"); got != "# guest\n" {
		t.Errorf("ubuntu/guest/mise.toml = %q, want the release's", got)
	}
	if got := apply(t, tree); len(got) != 0 {
		t.Errorf("the second run planned %q, want nothing", got)
	}
	for _, left := range []string{".ws.staging", ".ws.old"} {
		if _, err := os.Lstat(filepath.Join(filepath.Dir(tree.Dir), left)); !os.IsNotExist(err) {
			t.Errorf("the run left %s: %v", left, err)
		}
	}
}

// A run replaces the whole tree for one path that differs: a file changed, missing or added, a
// mode, or a directory that the archive lacks.
func TestTreeReplacesATreeThatDiffers(t *testing.T) {
	t.Parallel()
	for name, change := range map[string]func(dir string) error{
		"a changed file": func(dir string) error {
			return os.WriteFile(filepath.Join(dir, "mise.toml"), []byte("# by hand\n"), 0o600)
		},
		"a missing file": func(dir string) error { return os.Remove(filepath.Join(dir, "ubuntu/guest/mise.toml")) },
		"a file more": func(dir string) error {
			return os.WriteFile(filepath.Join(dir, "mise.local.toml"), []byte("# a trial\n"), 0o600)
		},
		"a mode":           func(dir string) error { return os.Chmod(filepath.Join(dir, "mise.toml"), 0o755) }, //nolint:gosec // the case
		"a directory more": func(dir string) error { return os.MkdirAll(filepath.Join(dir, ".cache/go"), 0o750) },
		"a link for a file": func(dir string) error {
			if err := os.Remove(filepath.Join(dir, "mise.toml")); err != nil {
				return err
			}
			return os.Symlink("ubuntu/guest/mise.toml", filepath.Join(dir, "mise.toml"))
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			tree := treeOf(t, older)
			apply(t, tree)
			if err := change(tree.Dir); err != nil {
				t.Fatal(err)
			}
			if !moves(t, tree) {
				t.Error("Moves() = false for a tree changed by hand")
			}
			want := "replace " + tree.Dir + " by the tree of v1.2.3, where 1 of its paths differ"
			if got := apply(t, tree); len(got) != 1 || got[0] != want {
				t.Fatalf("the run planned %q, want %q", got, want)
			}
			if got := apply(t, tree); len(got) != 0 {
				t.Errorf("the run after it planned %q, want nothing", got)
			}
			if got := read(t, tree, "mise.toml"); got != "# v1.2.3\n" {
				t.Errorf("mise.toml = %q, want the release's", got)
			}
			if got := read(t, tree, "mise.local.toml"); got != "" {
				t.Errorf("mise.local.toml stands with %q, want it gone", got)
			}
		})
	}
}

// A tree moves from one release to another. A missing tree, one that stands as the archive holds
// it and a run in place move none.
func TestTreeMovesBetweenReleases(t *testing.T) {
	t.Parallel()
	tree := treeOf(t, older)
	if moves(t, tree) {
		t.Error("Moves() = true for a missing tree")
	}
	apply(t, tree)
	if moves(t, tree) {
		t.Error("Moves() = true for the tree as the run left it")
	}
	next := tree
	next.Archive, next.Tag = setuptest.Tree(newer), "v1.3.0"
	if !moves(t, next) {
		t.Error("Moves() = false for the tree of another release")
	}
	next.InPlace = true
	if moves(t, next) {
		t.Error("Moves() = true for a run in place")
	}
	next.InPlace = false
	want := "replace " + tree.Dir + " by the tree of v1.3.0, where 4 of its paths differ"
	if got := apply(t, next); len(got) != 1 || got[0] != want {
		t.Fatalf("the run planned %q, want %q", got, want)
	}
	if got := read(t, next, "ubuntu/guest/mise.toml"); got != "" {
		t.Errorf("ubuntu/guest/mise.toml stands with %q, want the older release's file gone", got)
	}
	if got := read(t, next, "macos/mise.toml"); got != "# mac\n" {
		t.Errorf("macos/mise.toml = %q, want the newer release's", got)
	}
}

func TestTreeReplacesAFileInItsPlace(t *testing.T) {
	t.Parallel()
	tree := treeOf(t, older)
	if err := os.WriteFile(tree.Dir, []byte("no tree\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := apply(t, tree); len(got) != 1 || !strings.Contains(got[0], "where 4 of its paths differ") {
		t.Fatalf("the run planned %q, want the whole tree replaced", got)
	}
	if got := apply(t, tree); len(got) != 0 {
		t.Errorf("the run after it planned %q, want nothing", got)
	}
}

func TestTreeInPlaceLeavesTheTreeAsItStands(t *testing.T) {
	t.Parallel()
	tree := treeOf(t, older)
	tree.InPlace, tree.Archive, tree.Tag = true, nil, ""
	if err := os.Mkdir(tree.Dir, 0o750); err != nil {
		t.Fatal(err)
	}
	if got := apply(t, tree); len(got) != 0 {
		t.Errorf("a run in place planned %q, want nothing", got)
	}
}

func TestTreeRefusesABuildThatHoldsNone(t *testing.T) {
	t.Parallel()
	tree := treeOf(t, older)
	tree.Archive = nil
	if _, err := tree.Plan(t.Context()); err == nil || !strings.Contains(err.Error(), "this ws holds no tree") ||
		!strings.Contains(err.Error(), "--in-place") {
		t.Errorf("Plan() = %v, want the build's missing tree and --in-place named", err)
	}
	tree.Archive = []byte("no archive")
	if _, err := tree.Plan(t.Context()); err == nil || !strings.Contains(err.Error(), "cannot read the tree") {
		t.Errorf("Plan() = %v, want the archive refused", err)
	}
}

func TestTreeRefusesAnythingButAReleaseTag(t *testing.T) {
	t.Parallel()
	for _, tag := range []string{"", "main", "v1.2", "v1.2.3-dirty", "v1.2.3 --upload-pack=x"} {
		tree := treeOf(t, older)
		tree.Tag = tag
		if _, err := tree.Plan(t.Context()); err == nil || !strings.Contains(err.Error(), "is no release tag") {
			t.Errorf("Plan() with the tag %q = %v, want it refused", tag, err)
		}
	}
}

func TestReleaseTag(t *testing.T) {
	t.Parallel()
	for _, version := range []string{"v1.2.3", "v1.2.3-rc.1"} {
		if tag, err := setup.ReleaseTag(version); err != nil || tag != version {
			t.Errorf("ReleaseTag(%q) = %q, %v, want the version", version, tag, err)
		}
	}
	for _, version := range []string{"devel", "v1.2.3-0.20250101000000-abcdef123456", "v1.2.3+dirty", ""} {
		if _, err := setup.ReleaseTag(version); err == nil || !strings.Contains(err.Error(), "--in-place") {
			t.Errorf("ReleaseTag(%q) = %v, want an error that names --in-place", version, err)
		}
	}
}

// git's own archive holds a header that names the commit, each directory, a link and a file that
// runs: the tree that the build embeds. Its unpack leaves each as git holds it.
func TestTreeTakesGitsArchive(t *testing.T) {
	t.Parallel()
	repo := t.TempDir()
	git := func(args ...string) []byte {
		cmd := exec.CommandContext(t.Context(), "git", append([]string{"-C", repo}, args...)...) //nolint:gosec // the test's own arguments
		cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + repo, "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1",
			"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.org", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.org"}
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("git %v: %v", args, err)
		}
		return out
	}
	git("init", "-q")
	for name, mode := range map[string]os.FileMode{"mise.toml": 0o644, "ubuntu/host/run": 0o755} {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(repo, name)), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(repo, name), []byte("# "+name+"\n"), mode); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("../../mise.toml", filepath.Join(repo, "ubuntu/host/mise.toml")); err != nil {
		t.Fatal(err)
	}
	git("add", ".")
	git("commit", "-q", "-m", "a release")
	tree := treeOf(t, nil)
	tree.Archive = git("-c", "tar.umask=0022", "archive", "--format=tar.gz", "HEAD")

	if got := apply(t, tree); len(got) != 1 {
		t.Fatalf("the first run planned %q, want the unpack", got)
	}
	if got := apply(t, tree); len(got) != 0 {
		t.Errorf("the second run planned %q, want nothing", got)
	}
	if target, err := os.Readlink(filepath.Join(tree.Dir, "ubuntu/host/mise.toml")); err != nil || target != "../../mise.toml" {
		t.Errorf("the link points to %q, %v, want ../../mise.toml", target, err)
	}
	for name, want := range map[string]os.FileMode{"mise.toml": 0o644, "ubuntu/host/run": 0o755, "ubuntu/host": 0o755 | os.ModeDir} {
		if info, err := os.Lstat(filepath.Join(tree.Dir, name)); err != nil || info.Mode() != want {
			t.Errorf("%s has mode %v, %v, want %v", name, info.Mode(), err, want)
		}
	}
}

// On a Mac ws runs as the user, and root owns the tree. So the unpack runs through sudo, with the
// archive on its input, and each read is the user's.
func TestTreeAsUserUnpacksBySudoAndReadsAsTheUser(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	tree := setup.Tree{M: m, Dir: "/opt/ws", Archive: setuptest.Tree(older), Tag: "v1.2.3", AsUser: true}
	m.Results["sh -c "+setup.SwapScript+" sh /opt/ws "+setup.UnpackFlags] = effecttest.Result{}
	if got := apply(t, tree); len(got) != 1 {
		t.Fatalf("the first run planned %q, want the unpack", got)
	}
	if len(m.Inputs) != 1 || m.Inputs[0] != string(tree.Archive) {
		t.Errorf("the unpack got %d inputs, want the archive alone", len(m.Inputs))
	}
	setuptest.Stand(m, "/opt/ws", older)
	m.Calls = nil
	if got := apply(t, tree); len(got) != 0 {
		t.Errorf("the run on the tree that stands planned %q, want nothing", got)
	}
	for _, call := range m.Calls {
		if strings.HasPrefix(call, "root ") || strings.HasPrefix(call, "run ") {
			t.Errorf("a run that changes nothing ran %q, want reads alone", call)
		}
	}
}
