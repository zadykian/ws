package devtools_test

import (
	"archive/tar"
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"slices"
	"testing"
	"testing/fstest"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
)

// sdkTar is a tarball of one file, ./sdk, that holds body.
func sdkTar(t *testing.T, body string) []byte {
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	if err := tw.WriteHeader(&tar.Header{Name: "./sdk", Typeflag: tar.TypeReg, Mode: 0o644, Size: int64(len(body))}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write([]byte(body)); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// The SDKs are the shared file's: a guest unpacks each of its versions in its order, each checked
// against the file's sum for the machine's platform. The test's own file holds fake versions.
func TestDotnetUnpacksTheSharedFilesSDKs(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ arch, platform string }{{"amd64", "linux-x64"}, {"arm64", "linux-arm64"}} {
		m, e := machine(t)
		m.Results["dpkg --print-architecture"] = effecttest.Result{Out: []byte(c.arch + "\n")}
		m.Dirs["/usr/local/share"] = 0o755
		data, urls := "", []string{}
		for _, v := range []string{"1.0.100", "2.0.100"} {
			data += fmt.Sprintf("[[sdk]]\nversion = %q\n[sdk.sha256]\n", v)
			for _, p := range []string{"linux-x64", "linux-arm64"} {
				body := sdkTar(t, v+" "+p)
				url := fmt.Sprintf("https://builds.dotnet.microsoft.com/dotnet/Sdk/%s/dotnet-sdk-%s-%s.tar.gz", v, v, p)
				m.Pages[url] = body
				data += fmt.Sprintf("%s = \"%x\"\n", p, sha256.Sum256(body))
				if p == c.platform {
					urls = append(urls, url)
				}
			}
		}
		fsys := role(t)
		fsys["devtools/files/dotnet/sdks.toml"] = &fstest.MapFile{Data: []byte(data + "[roslyn]\nversion = \"0.1.0\"\n")}
		all, err := kind.Load(e, fsys)
		if err != nil {
			t.Fatal(err)
		}
		i := slices.IndexFunc(all, func(u kind.Unit) bool { return u.Name == "tree/devtools-dotnet" })
		if i < 0 {
			t.Fatalf("no tree/devtools-dotnet in %q", kind.Names(all))
		}
		write(t, e, all[i:i+1])
		for _, url := range urls {
			if !slices.Contains(m.Calls, "download "+url) {
				t.Errorf("%s: calls %q, want the download of %s", c.arch, m.Calls, url)
			}
		}
		if got, want := string(m.Files["/usr/local/share/dotnet/sdk"]), "2.0.100 "+c.platform; got != want {
			t.Errorf("%s: sdk = %q, want the later archive's %q", c.arch, got, want)
		}
	}
}

// Both sides read one file: the role's is a link to internal/'s.
func TestDotnetSDKsAreTheSharedFile(t *testing.T) {
	t.Parallel()
	if got, err := os.Readlink("files/dotnet/sdks.toml"); err != nil || got != "../../../../../internal/dotnet/sdks.toml" {
		t.Errorf("files/dotnet/sdks.toml links to %q, %v; want internal/dotnet/sdks.toml", got, err)
	}
}
