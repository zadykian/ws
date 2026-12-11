// Package setuptest builds what the tests of setup's steps serve: mise's release archive.
package setuptest

import (
	"archive/tar"
	"bytes"

	"github.com/klauspost/compress/zstd"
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
