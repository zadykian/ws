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
)

// Tree keeps the host's tree of ws in a guest, where the host's ws names no release, so the guest
// runs it in place. The tree is what git lists in the checkout, less what it ignores and any
// mise.local.toml, so .git and .cache stay behind. A difference pushes the whole tree again.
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
		return fmt.Sprintf("d %o", e.mode)
	case 'f':
		return fmt.Sprintf("f %o %x", e.mode, sha256.Sum256(e.body))
	}
	return "l " + e.target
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

// replaceScript unpacks the tarball on its standard input into a hidden directory beside the
// tree, $1, which then replaces the tree whole. The entries keep their owner, 0:0, and their modes.
const replaceScript = `set -e
staging=$(dirname "$1")/.$(basename "$1").staging
rm -rf -- "$staging"
mkdir -m 0755 -- "$staging"
tar -x -m --numeric-owner --same-owner --same-permissions -C "$staging" -f -
rm -rf -- "$1"
mv -- "$staging" "$1"`

// Plan lists the host's tree, then the guest's, and plans the push where they differ. A host's tree
// that is no checkout fails, as git lists nothing there. A guest that does not run, or holds no
// tree, is due.
func (t Tree) Plan(ctx context.Context) ([]resource.Change, error) {
	want, err := t.host(ctx)
	if err != nil {
		return nil, err
	}
	guest := Exec{M: t.M, Name: t.Guest}
	up, err := guest.Runs(ctx)
	if err != nil || !up {
		return []resource.Change{pushTree{t, want, len(want)}}, err
	}
	out, err := guest.Script(ctx, Probe.UpTo(listCap), listScript, listProgram, t.Dir)
	if errors.Is(err, errMissing) {
		return []resource.Change{pushTree{t, want, len(want)}}, nil
	}
	if err != nil {
		return nil, err
	}
	var have map[string]string
	if err := json.Unmarshal(out, &have); err != nil {
		return nil, fmt.Errorf("the guest %s listed %s in a form ws does not read: %w", t.Guest, t.Dir, err)
	}
	if n := differing(want, have); n > 0 {
		return []resource.Change{pushTree{t, want, n}}, nil
	}
	return nil, nil
}

// host lists the host's tree by git, with each directory above a path.
func (t Tree) host(ctx context.Context) (map[string]treeEntry, error) {
	out, err := t.M.Run(ctx, "git", "-C", t.Dir, "ls-files", "-z", "-co", "--exclude-standard", "--exclude=mise.local.toml")
	if err != nil {
		return nil, fmt.Errorf("the host's tree %s is no checkout, so the guest %s cannot take it: %w", t.Dir, t.Guest, err)
	}
	tree := map[string]treeEntry{}
	for p := range strings.SplitSeq(string(out), "\x00") {
		if p == "" {
			continue
		}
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

// entry reads one path that git lists: a link, or a regular file with its body.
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
func differing(want map[string]treeEntry, have map[string]string) int {
	n := 0
	for p, e := range want {
		if have[p] != e.String() {
			n++
		}
	}
	for p := range have {
		if _, ok := want[p]; !ok {
			n++
		}
	}
	return n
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
	_, err = Exec{M: c.t.M, Name: c.t.Guest}.Script(ctx, Push.fed(tarball), replaceScript, c.t.Dir)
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
