package archive_test

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/klauspost/compress/zstd"

	"github.com/zadykian/ws/engine/core/internal/archive"
)

// codec is the compression of a test's tarball.
type codec string

const (
	plain   codec = "plain"
	gzipped codec = "gzip"
	zstded  codec = "zstd"
)

type entry struct {
	name, body, link string
	typ              byte
	mode             int64
}

func tarball(t *testing.T, c codec, entries ...entry) []byte {
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	for _, e := range entries {
		if e.typ == 0 {
			e.typ = tar.TypeReg
		}
		hdr := &tar.Header{Name: e.name, Typeflag: e.typ, Mode: e.mode, Linkname: e.link}
		if e.typ == tar.TypeReg {
			hdr.Size = int64(len(e.body))
		}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(e.body)); err != nil && e.typ == tar.TypeReg {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	switch c {
	case plain:
		return buf.Bytes()
	case gzipped:
		zw := gzip.NewWriter(&out)
		_, _ = zw.Write(buf.Bytes())
		_ = zw.Close()
	case zstded:
		zw, err := zstd.NewWriter(&out)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = zw.Write(buf.Bytes())
		_ = zw.Close()
	}
	return out.Bytes()
}

func extractTo(t *testing.T, data []byte, strip int) (string, error) {
	dir := filepath.Join(t.TempDir(), "tree")
	if err := os.Mkdir(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = root.Close() }() // the test reads through paths
	return dir, archive.Extract(bytes.NewReader(data), root, strip)
}

func TestExtractStripsTheTopDirectory(t *testing.T) {
	t.Parallel()
	for _, c := range []codec{gzipped, zstded, plain} {
		data := tarball(t, c,
			entry{name: "go/", typ: tar.TypeDir, mode: 0o755},
			entry{name: "go/VERSION", body: "go1.27.3\n", mode: 0o644},
			entry{name: "go/bin/", typ: tar.TypeDir, mode: 0o755},
			entry{name: "go/bin/go", body: "#!", mode: 0o755},
			entry{name: "go/bin/gofmt", typ: tar.TypeSymlink, link: "go"},
			entry{name: "go/bin/version", typ: tar.TypeSymlink, link: "../VERSION"},
			entry{name: "go/bin/again", typ: tar.TypeLink, link: "go/bin/go"},
		)
		dir, err := extractTo(t, data, 1)
		if err != nil {
			t.Fatalf("%s: %v", c, err)
		}
		got, err := os.ReadFile(filepath.Join(dir, "VERSION")) //nolint:gosec // a path in the test's own temp tree
		if err != nil || string(got) != "go1.27.3\n" {
			t.Errorf("%s: VERSION is %q, %v", c, got, err)
		}
		if fi, err := os.Stat(filepath.Join(dir, "bin", "go")); err != nil || fi.Mode().Perm() != 0o755 {
			t.Errorf("%s: bin/go is %v, %v", c, fi, err)
		}
		if l, err := os.Readlink(filepath.Join(dir, "bin", "gofmt")); err != nil || l != "go" {
			t.Errorf("%s: gofmt links to %q, %v", c, l, err)
		}
		if b, err := os.ReadFile(filepath.Join(dir, "bin", "again")); err != nil || string(b) != "#!" { //nolint:gosec // a path in the test's own temp tree
			t.Errorf("%s: the hard link reads %q, %v", c, b, err)
		}
		if _, err := os.Stat(filepath.Join(dir, "go")); err == nil {
			t.Errorf("%s: the top directory was kept", c)
		}
	}
}

func TestExtractKeepsTheNamesWithNoStrip(t *testing.T) {
	t.Parallel()
	dir, err := extractTo(t, tarball(t, gzipped, entry{name: "a/b", body: "x", mode: 0o600}), 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "a", "b")); err != nil {
		t.Error(err)
	}
}

func TestExtractRefuses(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		entries []entry
		want    string
	}{
		{"an absolute name", []entry{{name: "/etc/x", body: "x"}}, "absolute"},
		{"a name that goes up", []entry{{name: "a/../../x", body: "x"}}, "leaves the directory"},
		{"a name through a link out", []entry{
			{name: "a/l", typ: tar.TypeSymlink, link: "/tmp"},
			{name: "a/l/x", body: "x"},
		}, "leaves the directory"},
		{"a link out of the tree", []entry{
			{name: "a/l", typ: tar.TypeSymlink, link: "../.."},
			{name: "a/l/x", body: "x"},
		}, "leaves the directory"},
		{"a link up from its own directory", []entry{{name: "a/b/l", typ: tar.TypeSymlink, link: "../../x"}}, "leaves"},
		{"a link under a link", []entry{
			{name: "a/d", typ: tar.TypeSymlink, link: "."},
			{name: "a/d/l", typ: tar.TypeSymlink, link: "../x"},
		}, "under a link"},
		{"a hard link to a link", []entry{
			{name: "a/b/l", typ: tar.TypeSymlink, link: "../f"},
			{name: "a/h", typ: tar.TypeLink, link: "a/b/l"},
		}, "leaves"},
		{"a hard link to a name that goes up", []entry{{name: "a/h", typ: tar.TypeLink, link: "../x"}}, "leaves"},
		{"a device", []entry{{name: "a/d", typ: tar.TypeChar}}, "type"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir, err := extractTo(t, tarball(t, gzipped, tt.entries...), 1)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("got %v, want an error with %q", err, tt.want)
			}
			if _, err := os.Stat(filepath.Join(filepath.Dir(dir), "x")); err == nil {
				t.Error("a file was written beside the tree")
			}
		})
	}
}

func TestExtractFailsOnACutArchive(t *testing.T) {
	t.Parallel()
	for _, c := range []codec{gzipped, zstded} {
		data := tarball(t, c, entry{name: "a/b", body: strings.Repeat("x", 5000)})
		if _, err := extractTo(t, data[:len(data)/2], 1); err == nil {
			t.Errorf("%s: a cut archive unpacked", c)
		}
	}
	if _, err := extractTo(t, []byte("not a tarball at all, 512 bytes needed"), 1); err == nil {
		t.Error("garbage unpacked")
	}
}
