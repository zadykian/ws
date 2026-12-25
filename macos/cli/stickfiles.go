package cli

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/macos/values"
)

// bsdtar is macOS's own, which reads an ISO as an archive. Homebrew's may stand before it on PATH.
const bsdtar = "/usr/bin/bsdtar"

// installerFiles are the files, directories and symlinks of the ISO or of a stick, by their paths
// from the top.
type installerFiles struct {
	files map[string]fileSum
	dirs  []string
	links []string
}

// fileSum is a file's size, and its SHA-256 in hex.
type fileSum struct {
	size int64
	sum  string
}

// filesOf lists what of holds by bsdtar, which writes each file's size and SHA-256 as an mtree.
// of are its last arguments: @ISO, or -C and a directory with the names to read there.
func filesOf(ctx context.Context, m effect.Machine, of ...string) (installerFiles, error) {
	args := []string{"-c", "-f", "-", "--format=mtree", "--options=!all,type,size,sha256", "--no-mac-metadata"}
	out, err := m.Run(ctx, bsdtar, append(args, of...)...)
	if err != nil {
		return installerFiles{}, err
	}
	return parseMtree(string(out))
}

// parseMtree reads the lines of an mtree, each a path and its KEY=VALUEs. A file with no SHA-256
// fails, as a comparison would pass it unread.
func parseMtree(text string) (installerFiles, error) {
	t := installerFiles{files: map[string]fileSum{}}
	for line := range strings.Lines(text) {
		f := strings.Fields(line)
		if len(f) == 0 || strings.HasPrefix(f[0], "#") || f[0] == "." {
			continue
		}
		name := strings.TrimPrefix(unescape(f[0]), "./")
		keys := map[string]string{}
		for _, kv := range f[1:] {
			k, v, _ := strings.Cut(kv, "=")
			keys[k] = v
		}
		switch keys["type"] {
		case "dir":
			t.dirs = append(t.dirs, name)
		case "link":
			t.links = append(t.links, name)
		case "file":
			size, err := strconv.ParseInt(keys["size"], 10, 64)
			if err != nil || len(keys["sha256digest"]) != 64 {
				return installerFiles{}, fmt.Errorf("bsdtar gives no size and SHA-256 of %s", name)
			}
			t.files[name] = fileSum{size, keys["sha256digest"]}
		default:
			return installerFiles{}, fmt.Errorf("%s is no file, directory or symlink: %q", name, keys["type"])
		}
	}
	if len(t.files) == 0 {
		return installerFiles{}, errors.New("bsdtar lists no file")
	}
	return t, nil
}

// unescape reads an mtree's path, where \ooo stands for a byte such as a blank or a #.
func unescape(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+3 < len(s) {
			if n, err := strconv.ParseUint(s[i+1:i+4], 8, 8); err == nil {
				b.WriteByte(byte(n))
				i += 3
				continue
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

// need is the room that a FAT32 volume of the files takes at most. Each takes whole clusters, of
// 64 KiB at most, and 32 MiB hold the volume's own tables and the server's answers.
func (t installerFiles) need() int64 {
	const cluster = 64 << 10
	n := int64(32<<20) + int64(len(t.dirs))*cluster
	for _, f := range t.files {
		n += (f.size + cluster - 1) / cluster * cluster
	}
	return n
}

// tops are the names at the top that the files and directories lie under.
func (t installerFiles) tops() []string {
	seen := map[string]bool{}
	for _, name := range slices.Concat(t.dirs, slices.Collect(maps.Keys(t.files))) {
		top, _, _ := strings.Cut(name, "/")
		seen[top] = true
	}
	return slices.Sorted(maps.Keys(seen))
}

// excludes are the arguments that make bsdtar leave the symlinks out, each a pattern of the one
// path from the top.
func (t installerFiles) excludes() []string {
	literal := strings.NewReplacer(`\`, `\\`, "*", `\*`, "?", `\?`, "[", `\[`)
	var args []string
	for _, name := range t.links {
		args = append(args, "--exclude", "^"+literal.Replace(name)+"$")
	}
	return args
}

// refuseLinks is an error that names each symlink of t that the stick mounted at mount holds, whether
// as a symlink or as anything else.
func (t installerFiles) refuseLinks(m effect.Machine, mount string) error {
	var held []string
	for _, name := range t.links {
		_, err := m.Stat(path.Join(mount, name))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return fmt.Errorf("cannot tell whether %s holds %s: %w", mount, name, err)
		}
		held = append(held, name)
	}
	if len(held) == 0 {
		return nil
	}
	return fmt.Errorf("%s holds %s, a symlink on the ISO, which no stick may hold: delete it there, and the stick is "+
		"ready for ws macos servers add", mount, values.List(held))
}

// lack is an error that names what of t the stick holds otherwise or not at all. The stick may
// hold more, as macOS writes files of its own.
func (t installerFiles) lack(stick installerFiles) error {
	var bad []string
	for name, f := range t.files {
		if stick.files[name] != f {
			bad = append(bad, name)
		}
	}
	for _, name := range t.dirs {
		if !slices.Contains(stick.dirs, name) {
			bad = append(bad, name)
		}
	}
	if len(bad) == 0 {
		return nil
	}
	slices.Sort(bad)
	return fmt.Errorf("%d of the ISO's %d files and directories do not read back as the ISO's, among them %s",
		len(bad), len(t.files)+len(t.dirs), values.List(bad[:min(3, len(bad))]))
}
