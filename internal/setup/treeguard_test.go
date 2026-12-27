package setup_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/internal/setup"
	"github.com/zadykian/ws/internal/setup/setuptest"
)

// A clone in the tree's place holds commits that no archive brings back, so no run replaces it.
func TestTreeRefusesAClone(t *testing.T) {
	t.Parallel()
	tree := treeOf(t, older)
	apply(t, tree)
	if err := os.Mkdir(filepath.Join(tree.Dir, ".git"), 0o750); err != nil {
		t.Fatal(err)
	}
	_, err := tree.Plan(t.Context())
	if err == nil || !strings.Contains(err.Error(), "holds a git repository") || !strings.Contains(err.Error(), "--in-place") {
		t.Errorf("Plan() = %v, want the clone refused, with --in-place named", err)
	}
	if _, err := tree.Moves(); err == nil {
		t.Error("Moves() took a clone, want Plan's refusal")
	}
	tree.InPlace = true
	if got := apply(t, tree); len(got) != 0 {
		t.Errorf("a run in place planned %q on a clone, want nothing", got)
	}
}

// A cache or a build's output beside the tree's files is one path that differs, whatever it holds.
func TestTreeReadsNoPathThatTheArchiveLacks(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	tree := setup.Tree{M: m, Dir: "/opt/ws", Archive: setuptest.Tree(older), Tag: "v1.2.3"}
	setuptest.Stand(m, "/opt/ws", older)
	m.Dirs["/opt/ws/.cache"] = 0o755
	m.Files["/opt/ws/.cache/go/big"] = []byte("a build's output")
	m.Dirs["/opt/ws/.cache/go"] = 0o755
	m.Files["/opt/ws/ubuntu/notes"] = []byte("by hand")
	changes, err := tree.Plan(t.Context())
	if err != nil || len(changes) != 1 {
		t.Fatalf("Plan() = %v, %v, want one change", changes, err)
	}
	if want := "replace /opt/ws by the tree of v1.2.3, where 2 of its paths differ"; changes[0].String() != want {
		t.Errorf("the plan is %q, want %q", changes[0], want)
	}
	for _, call := range m.Calls {
		if strings.Contains(call, "/opt/ws/.cache") || strings.Contains(call, "/opt/ws/ubuntu/notes") {
			t.Errorf("the plan ran %q, want no read of a path that the archive lacks", call)
		}
	}
}

// On a Mac the read is the user's, so a file that root closed differs, and the plan goes on to
// replace the tree. The guard stops at a closed directory before the tree's step.
func TestTreeCountsAFileThatItsUserMayNotRead(t *testing.T) {
	t.Parallel()
	if os.Geteuid() == 0 {
		t.Skip("root reads every file")
	}
	tree := treeOf(t, older)
	apply(t, tree)
	if err := os.Chmod(filepath.Join(tree.Dir, "mise.toml"), 0); err != nil {
		t.Fatal(err)
	}
	changes, err := tree.Plan(t.Context())
	if err != nil || len(changes) != 1 {
		t.Fatalf("Plan() = %v, %v, want one change", changes, err)
	}
	if got := changes[0].String(); !strings.HasSuffix(got, "where 1 of its paths differ") {
		t.Errorf("the plan is %q, want one path that differs", got)
	}
}

// swap runs the unpack's script on the tree in dir, with input as the archive.
func swap(t *testing.T, dir string, input []byte) error {
	cmd := exec.CommandContext(t.Context(), "sh", "-c", setup.SwapScript, "sh", dir, setup.UnpackFlags) //nolint:gosec // the test's own directory
	cmd.Stdin = bytes.NewReader(input)
	return cmd.Run()
}

// An unpack that fails keeps the tree that stood: the old one goes only once the new one is whole.
func TestTreeKeepsTheOldOneWhereTheUnpackFails(t *testing.T) {
	t.Parallel()
	tree := treeOf(t, older)
	apply(t, tree)
	if err := swap(t, tree.Dir, []byte("no archive")); err == nil {
		t.Fatal("the unpack of no archive passed")
	}
	if got := read(t, tree, "mise.toml"); got != "# v1.2.3\n" {
		t.Errorf("mise.toml = %q after a failed unpack, want the old tree's", got)
	}
	if got := apply(t, tree); len(got) != 0 {
		t.Errorf("the run after it planned %q, want nothing", got)
	}
}

// A run cut between its two renames leaves no tree, and the old one aside. The next run puts it
// back first, so an unpack that then fails still leaves a tree.
func TestTreePutsBackTheOldOneThatACutRunMovedAside(t *testing.T) {
	t.Parallel()
	tree := treeOf(t, older)
	apply(t, tree)
	aside := filepath.Join(filepath.Dir(tree.Dir), ".ws.old")
	if err := os.Rename(tree.Dir, aside); err != nil {
		t.Fatal(err)
	}
	if err := swap(t, tree.Dir, []byte("no archive")); err == nil {
		t.Fatal("the unpack of no archive passed")
	}
	if got := read(t, tree, "mise.toml"); got != "# v1.2.3\n" {
		t.Errorf("mise.toml = %q after a cut run and a failed unpack, want the old tree's", got)
	}
	if got := apply(t, tree); len(got) != 0 {
		t.Errorf("the run after it planned %q, want nothing", got)
	}
}

// A run cut at its last step leaves the old tree beside a new one that needs no unpack. The plan
// removes it then, and counts it as no move of the tree.
func TestTreeRemovesWhatACutRunLeftBesideAWholeTree(t *testing.T) {
	t.Parallel()
	tree := treeOf(t, older)
	apply(t, tree)
	aside := filepath.Join(filepath.Dir(tree.Dir), ".ws.old")
	if err := os.MkdirAll(filepath.Join(aside, "ubuntu"), 0o750); err != nil {
		t.Fatal(err)
	}
	if moves(t, tree) {
		t.Error("Moves() = true for what a cut run left, want false: the tree stays")
	}
	if got, want := apply(t, tree), "remove what a cut run left beside "+tree.Dir+": "+aside; len(got) != 1 || got[0] != want {
		t.Fatalf("the run planned %q, want %q", got, want)
	}
	if _, err := os.Lstat(aside); !os.IsNotExist(err) {
		t.Errorf("the old tree still stands beside the new one: %v", err)
	}
	if got := apply(t, tree); len(got) != 0 {
		t.Errorf("the run after it planned %q, want nothing", got)
	}
}

// A run that was cut leaves its two directories beside the tree, and one of them may be a link
// by now. The next run removes each, and follows no link.
func TestTreeClearsWhatACutRunLeft(t *testing.T) {
	t.Parallel()
	tree := treeOf(t, older)
	above := filepath.Dir(tree.Dir)
	elsewhere := filepath.Join(t.TempDir(), "kept")
	if err := os.WriteFile(elsewhere, []byte("another's\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Dir(elsewhere), filepath.Join(above, ".ws.staging")); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(above, ".ws.old/ubuntu"), 0o750); err != nil {
		t.Fatal(err)
	}
	if got := apply(t, tree); len(got) != 1 {
		t.Fatalf("the run planned %q, want the unpack", got)
	}
	if body, err := os.ReadFile(elsewhere); err != nil || string(body) != "another's\n" { //nolint:gosec // the test's own file
		t.Errorf("the file behind the link is %q, %v, want it kept", body, err)
	}
	names, err := os.ReadDir(above)
	if err != nil {
		t.Fatal(err)
	}
	var left []string
	for _, entry := range names {
		left = append(left, entry.Name())
	}
	if !slices.Equal(left, []string{"ws"}) {
		t.Errorf("beside the tree stand %q, want the tree alone", left)
	}
	if got := read(t, tree, "mise.toml"); got != "# v1.2.3\n" {
		t.Errorf("mise.toml = %q, want the release's", got)
	}
}
