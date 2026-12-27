// Package setuptest builds what the tests of setup's steps serve: mise's release archive, and the
// tree that a release's ws holds.
package setuptest

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"maps"
	"path"
	"slices"

	"github.com/klauspost/compress/zstd"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// MiseArchive returns a .tar.zst whose mise/bin/mise holds body, as mise's release archives do.
// The same body gives the same bytes, so a test may pin their SHA-256.
func MiseArchive(body string) []byte {
	var tarred bytes.Buffer
	tw := tar.NewWriter(&tarred)
	for _, h := range []*tar.Header{
		{Name: "mise/", Typeflag: tar.TypeDir, Mode: 0o755},
		{Name: "mise/bin/", Typeflag: tar.TypeDir, Mode: 0o755},
		{Name: "mise/bin/mise", Typeflag: tar.TypeReg, Mode: 0o755, Size: int64(len(body))},
	} {
		if err := tw.WriteHeader(h); err != nil {
			panic(err) // the headers are valid, and a buffer takes any write
		}
	}
	if _, err := tw.Write([]byte(body)); err != nil {
		panic(err) // the header sized the body
	}
	if err := tw.Close(); err != nil {
		panic(err) // a buffer takes any write
	}
	enc, err := zstd.NewWriter(nil)
	if err != nil {
		panic(err) // no option to refuse
	}
	defer func() { _ = enc.Close() }() // EncodeAll keeps no stream open
	return enc.EncodeAll(tarred.Bytes(), nil)
}

// dirsOf returns each directory above a path of files, sorted, so one comes before what it holds.
func dirsOf(files map[string]string) []string {
	seen := map[string]bool{}
	for p := range files {
		for dir := path.Dir(p); dir != "."; dir = path.Dir(dir) {
			seen[dir] = true
		}
	}
	return slices.Sorted(maps.Keys(seen))
}

// Tree returns files as the tar.gz that a release's ws holds: each directory at 0755, then each
// file at 0644, as git's archive lists them.
func Tree(files map[string]string) []byte {
	var zipped bytes.Buffer
	zw := gzip.NewWriter(&zipped)
	tw := tar.NewWriter(zw)
	for _, dir := range dirsOf(files) {
		if err := tw.WriteHeader(&tar.Header{Name: dir + "/", Typeflag: tar.TypeDir, Mode: 0o755}); err != nil {
			panic(err) // the header is valid, and a buffer takes any write
		}
	}
	for _, p := range slices.Sorted(maps.Keys(files)) {
		if err := tw.WriteHeader(&tar.Header{Name: p, Typeflag: tar.TypeReg, Mode: 0o644, Size: int64(len(files[p]))}); err != nil {
			panic(err) // the header is valid, and a buffer takes any write
		}
		if _, err := tw.Write([]byte(files[p])); err != nil {
			panic(err) // the header sized the body
		}
	}
	if err := tw.Close(); err != nil {
		panic(err) // a buffer takes any write
	}
	if err := zw.Close(); err != nil {
		panic(err) // a buffer takes any write
	}
	return zipped.Bytes()
}

// Stand puts files in dir of the fake machine, as the unpack of Tree(files) leaves them.
func Stand(m *effecttest.Machine, dir string, files map[string]string) {
	m.Dirs[dir] = 0o755
	for _, d := range dirsOf(files) {
		m.Dirs[path.Join(dir, d)] = 0o755
	}
	for p, body := range files {
		m.Files[path.Join(dir, p)] = []byte(body)
	}
}
