// Package archive extracts tar archives into a directory.
package archive

import (
	"archive/tar"
	"bufio"
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"

	"github.com/klauspost/compress/zstd"
)

// gzipMagic starts every gzip stream, and zstdMagic every zstd frame.
var (
	gzipMagic = []byte{0x1f, 0x8b}
	zstdMagic = []byte{0x28, 0xb5, 0x2f, 0xfd}
)

// Extract extracts a tar archive, gzip- or zstd-compressed or plain, into root. It drops the first
// strip components of each name, such as the one directory that a release tarball holds, and skips
// an entry that has no more. It writes through root alone, so no entry leaves it, and refuses a
// link that leads out of it. It handles directories, files, symlinks and hard links, and fails on
// any other entry.
func Extract(r io.Reader, root *os.Root, strip int) error {
	r, done, err := decompressed(r)
	if err != nil {
		return err
	}
	defer done()
	tr := tar.NewReader(r)
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		if err := extract(tr, hdr, root, strip); err != nil {
			return fmt.Errorf("%s: %w", hdr.Name, err)
		}
	}
}

// decompressed returns the tar stream of r: through gzip or zstd where r starts with the magic of
// either, else r unchanged. done frees the decoder.
func decompressed(r io.Reader) (tarStream io.Reader, done func(), err error) {
	br := bufio.NewReader(r)
	head, _ := br.Peek(len(zstdMagic)) // a short stream is plain, and tar's read fails it
	switch {
	case bytes.HasPrefix(head, gzipMagic):
		zr, err := gzip.NewReader(br)
		if err != nil {
			return nil, nil, err
		}
		return zr, func() { _ = zr.Close() }, nil // a read only stream
	case bytes.HasPrefix(head, zstdMagic):
		zr, err := zstd.NewReader(br)
		if err != nil {
			return nil, nil, err
		}
		return zr, zr.Close, nil
	}
	return br, func() {}, nil
}

// stripped returns the name without its first strip components, and whether any are left.
func stripped(name string, strip int) (string, bool, error) {
	if path.IsAbs(name) {
		return "", false, errors.New("an absolute name")
	}
	parts := strings.Split(path.Clean(name), "/")
	if slices.Contains(parts, "..") {
		return "", false, errors.New("a name that leaves the directory")
	}
	if len(parts) <= strip {
		return "", false, nil
	}
	return path.Join(parts[strip:]...), true, nil
}

func extract(r io.Reader, hdr *tar.Header, root *os.Root, strip int) error {
	if hdr.Typeflag == tar.TypeXGlobalHeader {
		return nil
	}
	name, ok, err := stripped(hdr.Name, strip)
	if err != nil || !ok {
		return err
	}
	perm := fs.FileMode(uint32(hdr.Mode & 0o777))
	if dir := path.Dir(name); dir != "." {
		if err := root.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	switch hdr.Typeflag {
	case tar.TypeDir:
		if err := root.MkdirAll(name, 0o755); err != nil {
			return err
		}
		return root.Chmod(name, perm)
	case tar.TypeReg:
		f, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, perm)
		if err != nil {
			return err
		}
		_, err = io.Copy(f, r)
		if err := errors.Join(err, f.Close()); err != nil {
			return err
		}
		return root.Chmod(name, perm)
	case tar.TypeSymlink:
		if err := inside(root, name, hdr.Linkname); err != nil {
			return err
		}
		return root.Symlink(hdr.Linkname, name)
	case tar.TypeLink:
		target, ok, err := stripped(hdr.Linkname, strip)
		if err != nil || !ok {
			return errors.Join(err, errors.New("a hard link to a name outside the tree"))
		}
		// A hard link to a link is a link at name, so its target is read from name's directory.
		if to, err := root.Readlink(target); err == nil {
			if err := inside(root, name, to); err != nil {
				return err
			}
		}
		return root.Link(target, name)
	default:
		return fmt.Errorf("an entry of type %q", hdr.Typeflag)
	}
}

// inside fails where a link at name to target leads out of root. It reads the target from the
// link's own directory, as os.Root makes any link and refuses only a write through one that leads
// out. It refuses a link under another link too, whose directory is then elsewhere than its name
// says.
func inside(root *os.Root, name, target string) error {
	dir := path.Dir(name)
	if to := path.Join(dir, target); path.IsAbs(target) || to == ".." || strings.HasPrefix(to, "../") {
		return errors.New("a link that leaves the directory")
	}
	for ; dir != "."; dir = path.Dir(dir) {
		info, err := root.Lstat(dir)
		if err != nil {
			return err
		}
		if info.Mode()&fs.ModeSymlink != 0 {
			return errors.New("a link under a link")
		}
	}
	return nil
}
