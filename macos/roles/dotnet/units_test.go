package dotnet_test

import (
	"archive/tar"
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/engine/core/step"
	"github.com/zadykian/ws/macos/facts"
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

// roslyn is a data file's pin of roslyn-language-server, at a fake version.
const roslyn = "[roslyn]\nversion = \"0.1.0-fake\"\n"

// macUnits loads the role's units on a Mac of the user v, its SDKs those of sdks, a file of the
// test's own.
func macUnits(t *testing.T, m *effecttest.Machine, sdks string) []kind.Unit {
	fsys := fstest.MapFS{"dotnet/files/sdks.toml": &fstest.MapFile{Data: []byte(sdks)}}
	for _, name := range []string{"units.toml.tmpl", "mise.macos.toml", "files/paths"} {
		text, err := os.ReadFile(name) //nolint:gosec // a file of the role, named above
		if err != nil {
			t.Fatal(err)
		}
		fsys["dotnet/"+name] = &fstest.MapFile{Data: text}
	}
	m.Results["id -u v"] = effecttest.Result{Out: []byte("501\n")}
	m.Results["id -g v"] = effecttest.Result{Out: []byte("20\n")}
	m.Results["dscl . -read /Users/v NFSHomeDirectory"] = effecttest.Result{Out: []byte("NFSHomeDirectory: /Users/v\n")}
	m.Dirs["/Users/v"], m.Dirs["/usr/local"], m.Dirs["/usr/local/share"] = 0o750, 0o755, 0o755
	m.Owners["/Users/v"] = [2]int{501, 20}
	units, err := kind.Load(kind.Env{M: m, Out: &effecttest.Out{}, Data: facts.Mac{User: "v", Home: "/Users/v"},
		System: kind.MacOS, User: "v", ToolsFiles: []string{"mise.toml", "mise.macos.toml"}}, fsys)
	if err != nil {
		t.Fatal(err)
	}
	return units
}

// The SDKs are the shared file's: the Mac unpacks each of its versions in its order, each checked
// against the file's sum for Apple silicon. The test's own file holds fake versions.
func TestDotnetUnpacksTheSharedFilesSDKs(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Results["uname -m"] = effecttest.Result{Out: []byte("arm64\n")}
	sdks, urls := "", []string{}
	for _, v := range []string{"1.0.100", "2.0.100"} {
		body := sdkTar(t, v)
		url := fmt.Sprintf("https://builds.dotnet.microsoft.com/dotnet/Sdk/%s/dotnet-sdk-%s-osx-arm64.tar.gz", v, v)
		m.Pages[url], urls = body, append(urls, url)
		sdks += fmt.Sprintf("[[sdk]]\nversion = %q\nsha256 = { linux-x64 = \"%x\", osx-arm64 = \"%x\" }\n",
			v, sha256.Sum256([]byte(v)), sha256.Sum256(body))
	}
	units := macUnits(t, m, sdks+roslyn)
	i := slices.IndexFunc(units, func(u kind.Unit) bool { return u.Name == "tree/dotnet" })
	if i < 0 {
		t.Fatalf("no tree/dotnet in %q", kind.Names(units))
	}
	if _, err := step.Run(t.Context(), kind.Steps(units[i:i+1]), &effecttest.Out{}, false); err != nil {
		t.Fatal(err)
	}
	for _, url := range urls {
		if !slices.Contains(m.Calls, "download "+url) {
			t.Errorf("calls %q, want the download of %s", m.Calls, url)
		}
	}
	if got := string(m.Files["/usr/local/share/dotnet/sdk"]); got != "2.0.100" {
		t.Errorf("sdk = %q, want the later archive's 2.0.100", got)
	}
}

// roslyn-language-server's command installs the shared file's version, and its check reads that
// version's directory of the store.
func TestRoslynIsTheSharedFilesVersion(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	units := macUnits(t, m, "[[sdk]]\nversion = \"1.0.100\"\nsha256 = { osx-arm64 = \""+strings.Repeat("0", 64)+"\" }\n"+roslyn)
	i := slices.IndexFunc(units, func(u kind.Unit) bool { return u.Name == "state/dotnet-roslyn" })
	if i < 0 {
		t.Fatalf("no state/dotnet-roslyn in %q", kind.Names(units))
	}
	p, err := units[i].Step.Plan(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, c := range p.Changes {
		got = append(got, step.Headline(c))
	}
	if len(got) != 1 || !strings.Contains(got[0], " --version 0.1.0-fake ") {
		t.Errorf("plan = %q, want the install of 0.1.0-fake", got)
	}
	store := "/Users/v/.dotnet/tools/.store/roslyn-language-server 0.1.0-fake"
	if !slices.ContainsFunc(m.Calls, func(c string) bool { return strings.HasSuffix(c, store) }) {
		t.Errorf("calls %q, want the check of 0.1.0-fake's directory", m.Calls)
	}
}

// Both sides read one file: the role's is a link to internal/'s.
func TestDotnetSDKsAreTheSharedFile(t *testing.T) {
	t.Parallel()
	if got, err := os.Readlink("files/sdks.toml"); err != nil || got != "../../../../internal/dotnet/sdks.toml" {
		t.Errorf("files/sdks.toml links to %q, %v; want internal/dotnet/sdks.toml", got, err)
	}
}
