package incus

import (
	"archive/tar"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/internal/setup"
)

// Tree keeps the host's tree of ws in a guest, where the host's ws names no release, so the guest
// runs it in place. The tree is what git lists in a checkout, less what it ignores. A tree that a
// release's ws unpacked holds no .git, and goes whole, less what unpushed names.
type Tree struct {
	M     effect.Machine
	Guest string
	// Dir is the tree, on the host and in the guest.
	Dir string
}

// treeEntry is a path of the tree: a directory, a file with its body, or a link.
type treeEntry struct {
	kind   byte // 'd', 'f' or 'l'
	mode   fs.FileMode
	body   []byte
	target string
}

// String is the entry's line of a manifest, as listProgram prints it in the guest.
func (e treeEntry) String() string {
	switch e.kind {
	case 'd':
		return setup.DirLine(e.mode)
	case 'f':
		sum := sha256.Sum256(e.body)
		return setup.FileLine(e.mode, sum[:])
	}
	return setup.LinkLine(e.target)
}

// listScript runs listProgram on the guest's tree, $2, and exits 3 where the tree is missing.
const listScript = `test -d "$2" || exit 3; exec python3 -I -c "$1" "$2"`

// listCap is how much the listing may print: ws's own tree takes about 240 KiB.
const listCap = 8 << 20

// listProgram prints the guest's tree as a JSON object of each path below it and its manifest's
// line, as treeEntry's String gives it. cloud-init runs on Python, so each guest holds python3.
const listProgram = `import hashlib, json, os, stat, sys
root = sys.argv[1]
out = {}
for top, dirs, files in os.walk(root):
    for name in dirs + files:
        full = os.path.join(top, name)
        st = os.lstat(full)
        mode = format(st.st_mode & 0o777, "o")
        if stat.S_ISLNK(st.st_mode):
            line = "l " + os.readlink(full)
        elif stat.S_ISDIR(st.st_mode):
            line = "d " + mode
        elif stat.S_ISREG(st.st_mode):
            with open(full, "rb") as f:
                line = "f " + mode + " " + hashlib.sha256(f.read()).hexdigest()
        else:
            line = "o"
        out[os.path.relpath(full, root)] = line
json.dump(out, sys.stdout)
`

// pushFlags are tar's in the guest: the entries keep their owner, 0:0, and their modes.
const pushFlags = "-x -m --numeric-owner --same-owner --same-permissions"

// Plan lists the host's tree, then the guest's, and plans the push where they differ. A host with
// no tree fails. A guest that does not run, or holds no tree, is due.
func (t Tree) Plan(ctx context.Context) ([]resource.Change, error) {
	want, err := t.host(ctx)
	if err != nil {
		return nil, err
	}
	guest := Exec{M: t.M, Name: t.Guest}
	up, err := guest.Runs(ctx)
	n := len(want)
	if err != nil || !up {
		return []resource.Change{pushTree{t, want, n}}, err
	}
	held, err := guest.holds(ctx, Probe.UpTo(listCap), t.Dir, func(out []byte) (bool, error) {
		var have setup.Lines
		if err := json.Unmarshal(out, &have); err != nil {
			return false, fmt.Errorf("the guest %s listed %s in a form ws does not read: %w", t.Guest, t.Dir, err)
		}
		if _, clone := have[".git"]; clone {
			return false, fmt.Errorf("the guest %s holds a git repository in %s, which the host's tree "+
				"would replace with its commits: move it away there", t.Guest, t.Dir)
		}
		n = differing(want, have)
		return n == 0, nil
	}, listScript, listProgram, t.Dir)
	if err != nil || held {
		return nil, err
	}
	return []resource.Change{pushTree{t, want, n}}, nil
}

// host lists the host's tree, with each directory above a path.
func (t Tree) host(ctx context.Context) (map[string]treeEntry, error) {
	paths, err := t.paths(ctx)
	if err != nil {
		return nil, err
	}
	tree := map[string]treeEntry{}
	for _, p := range paths {
		e, err := t.entry(p)
		if errors.Is(err, fs.ErrNotExist) {
			continue // git still tracks a file that the tree lost
		}
		if err != nil {
			return nil, err
		}
		tree[p] = e
		for dir := path.Dir(p); dir != "." && tree[dir].kind == 0; dir = path.Dir(dir) {
			info, err := t.M.Stat(path.Join(t.Dir, dir))
			if err != nil {
				return nil, err
			}
			tree[dir] = treeEntry{kind: 'd', mode: info.Mode.Perm()}
		}
	}
	return tree, nil
}

// paths lists the tree's files and links: by git in a checkout, and by a walk in a tree with no
// .git, which a release's ws unpacked.
func (t Tree) paths(ctx context.Context) ([]string, error) {
	if _, err := t.M.Stat(path.Join(t.Dir, ".git")); errors.Is(err, fs.ErrNotExist) {
		paths, err := t.walk("")
		if err != nil {
			return nil, fmt.Errorf("the host holds no tree in %s that the guest %s can take: %w", t.Dir, t.Guest, err)
		}
		return paths, nil
	}
	out, err := t.M.Run(ctx, "git", "-C", t.Dir, "ls-files", "-z", "-co", "--exclude-standard", "--exclude=mise.local.toml")
	if err != nil {
		return nil, fmt.Errorf("git cannot list the host's tree %s, so the guest %s cannot take it: %w", t.Dir, t.Guest, err)
	}
	var paths []string
	for p := range strings.SplitSeq(string(out), "\x00") {
		if p != "" {
			paths = append(paths, p)
		}
	}
	return paths, nil
}

// unpushed names what a tree with no .git may hold that git would ignore. That is a trial's
// config, and the caches that a build in place leaves, Go's toolchain among them.
var unpushed = []string{"mise.local.toml", ".cache", "__pycache__"}

// walk lists each file and link below rel, less what unpushed names, and follows no link.
func (t Tree) walk(rel string) ([]string, error) {
	names, err := t.M.ReadDir(path.Join(t.Dir, rel))
	if err != nil {
		return nil, err
	}
	var paths []string
	for _, name := range names {
		if slices.Contains(unpushed, name) {
			continue
		}
		p := path.Join(rel, name)
		info, err := t.M.Stat(path.Join(t.Dir, p))
		switch {
		case err != nil:
			return nil, err
		case info.Link == "" && info.Mode.IsDir():
			below, err := t.walk(p)
			if err != nil {
				return nil, err
			}
			paths = append(paths, below...)
		default:
			paths = append(paths, p)
		}
	}
	return paths, nil
}

// entry reads one path of the listing: a link, or a regular file with its body.
func (t Tree) entry(p string) (treeEntry, error) {
	full := path.Join(t.Dir, p)
	info, err := t.M.Stat(full)
	switch {
	case err != nil:
		return treeEntry{}, err
	case info.Link != "":
		return treeEntry{kind: 'l', target: info.Link}, nil
	case !info.Mode.IsRegular():
		return treeEntry{}, fmt.Errorf("%s is neither a file nor a link, so the guest %s cannot take it", full, t.Guest)
	}
	body, err := t.M.ReadFile(full)
	if err != nil {
		return treeEntry{}, err
	}
	return treeEntry{kind: 'f', mode: info.Mode.Perm(), body: body}, nil
}

// differing counts the paths that one tree lacks or holds otherwise than the other.
func differing(want map[string]treeEntry, have setup.Lines) int {
	lines := setup.Lines{}
	for p, e := range want {
		lines[p] = e.String()
	}
	return lines.Differ(have)
}

type pushTree struct {
	t       Tree
	want    map[string]treeEntry
	changed int
}

func (c pushTree) String() string {
	return fmt.Sprintf("push the host's tree %s to the guest %s, where %d of its paths differ", c.t.Dir, c.t.Guest, c.changed)
}

// Apply sends the tree as one tarball through incus exec, root's, with its modes.
func (c pushTree) Apply(ctx context.Context) error {
	tarball, err := tarTree(c.want)
	if err != nil {
		return err
	}
	_, err = Exec{M: c.t.M, Name: c.t.Guest}.Script(ctx, Push.fed(tarball), setup.SwapScript, c.t.Dir, pushFlags)
	return pushed(c.t.Dir, err)
}

// tarTree writes the tree as a tarball, in the order of its paths, so a directory comes before what
// it holds. Each entry is root's.
func tarTree(tree map[string]treeEntry) ([]byte, error) {
	var buf bytes.Buffer
	w := tar.NewWriter(&buf)
	for _, p := range slices.Sorted(maps.Keys(tree)) {
		e := tree[p]
		head := &tar.Header{Name: p, Mode: int64(e.mode)}
		switch e.kind {
		case 'd':
			head.Typeflag, head.Name = tar.TypeDir, p+"/"
		case 'f':
			head.Typeflag, head.Size = tar.TypeReg, int64(len(e.body))
		default:
			head.Typeflag, head.Linkname, head.Mode = tar.TypeSymlink, e.target, 0o777
		}
		if err := w.WriteHeader(head); err != nil {
			return nil, err
		}
		if _, err := w.Write(e.body); err != nil {
			return nil, err
		}
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
