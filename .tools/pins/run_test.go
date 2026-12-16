package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// The tests of .tools/run, which reads the pins that make pins writes. Each runs the script in a
// fake tree, with stand-ins for uname and curl. The curl serves the test's downloads by their
// base names, and logs each URL.

// fakeGoArchive is a .tar.gz of Go's tree that holds go/bin/go alone.
func fakeGoArchive(t *testing.T) string {
	t.Helper()
	var raw bytes.Buffer
	zw := gzip.NewWriter(&raw)
	tw := tar.NewWriter(zw)
	body := "#!/bin/sh\n"
	if err := tw.WriteHeader(&tar.Header{Name: "go/bin/go", Mode: 0o755, Size: int64(len(body)), Typeflag: tar.TypeReg}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write([]byte(body)); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return raw.String()
}

// goLock is a lock of mise's that holds go at version, with a URL and sum for each platform named.
func goLock(version, sum string, platforms ...string) string {
	text := "[[tools.go]]\nversion = \"" + version + "\"\nbackend = \"core:go\"\n\n"
	for _, p := range platforms {
		text += "[tools.go.\"platforms." + p + "\"]\nchecksum = \"sha256:" + sum + "\"\n" +
			"url = \"https://example.com/go" + version + "." + p + ".tar.gz\"\n\n"
	}
	return text + "[[tools.node]]\nversion = \"9.9.9\"\n\n[tools.node.\"platforms.linux-x64\"]\n" +
		"checksum = \"sha256:" + zeros + "\"\nurl = \"https://example.com/node.tar.gz\"\n"
}

// runTree writes a fake tree that holds .tools/run and files, with a downloads directory of the
// files of downloads, and returns its root.
func runTree(t *testing.T, files, downloads map[string]string) string {
	t.Helper()
	all := map[string]string{gatePinsFile: "# no gate\n"}
	for name, text := range files {
		all[name] = text
	}
	for name, text := range downloads {
		all["downloads/"+name] = text
	}
	root := writeTree(t, all)
	if err := os.Mkdir(filepath.Join(root, "bin"), 0o700); err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{
		".tools/run": readFile(t, filepath.Join(realRoot, ".tools/run")),
		"bin/uname":  "#!/bin/sh\ncase $1 in -s) echo \"$FAKE_OS\" ;; -m) echo \"$FAKE_ARCH\" ;; esac\n",
		"bin/curl": "#!/bin/sh\nout= url=\nwhile [ $# -gt 0 ]; do\n" +
			"    case $1 in -o) out=$2; shift ;; -*) ;; *) url=$1 ;; esac\n    shift\ndone\n" +
			"echo \"$url\" >>\"$FAKE_ROOT/curl.log\"\ncp \"$FAKE_ROOT/downloads/${url##*/}\" \"$out\"\n",
	} {
		effecttest.WriteProgram(t, filepath.Join(root, name), text)
	}
	return root
}

// runTool runs .tools/run -path name in the fake tree as the platform osName and arch name it, and
// returns its output and the URLs it fetched.
func runTool(t *testing.T, root, osName, arch, name string) (string, []string, error) {
	t.Helper()
	cmd := exec.Command(filepath.Join(root, ".tools/run"), "-path", name) //nolint:gosec // the test's own copy of the script
	cmd.Env = []string{"PATH=" + filepath.Join(root, "bin") + ":/usr/bin:/bin", "FAKE_OS=" + osName, "FAKE_ARCH=" + arch, "FAKE_ROOT=" + root}
	out, err := cmd.CombinedOutput()
	var urls []string
	if log, rerr := os.ReadFile(filepath.Join(root, "curl.log")); rerr == nil { //nolint:gosec // a file of the test's own tree
		urls = strings.Fields(string(log))
	}
	return string(out), urls, err
}

func TestRunTakesGoFromDevtoolsAndTheLocks(t *testing.T) {
	t.Parallel()
	archive := fakeGoArchive(t)
	sum := sumOf(archive)
	for _, c := range []struct{ os, arch, url string }{
		{"Linux", "x86_64", "https://example.com/go1.0.0.linux-x64.tar.gz"},
		{"Linux", "aarch64", "https://example.com/go1.0.0.linux-arm64.tar.gz"},
		{"Darwin", "arm64", "https://example.com/go1.0.0.macos-arm64.tar.gz"},
	} {
		t.Run(c.os+"-"+c.arch, func(t *testing.T) {
			root := runTree(t, map[string]string{
				"internal/devtools/tools.toml": "[tools]\n\"go:example.com/x\" = \"3.0.0\"\ngo = \"1.0.0\"\n",
				"ubuntu/guest/mise/mise.lock":  goLock("0.9.0", zeros, "linux-x64", "linux-arm64") + "\n" + goLock("1.0.0", sum, "linux-x64", "linux-arm64"),
				"macos/mise/mise.lock":         goLock("1.0.0", sum, "macos-arm64"),
			}, map[string]string{path.Base(c.url): archive})
			out, urls, err := runTool(t, root, c.os, c.arch, "go")
			if err != nil {
				t.Fatalf("run: %v: %s", err, out)
			}
			if want := filepath.Join(root, ".cache/tools/go-1.0.0/go/bin/go"); lastLine(out) != want {
				t.Errorf("run printed %q; want %s", out, want)
			}
			if len(urls) != 1 || urls[0] != c.url {
				t.Errorf("run fetched %q; want %s", urls, c.url)
			}
		})
	}
}

func TestRunFailsOnGoThatNoLockPins(t *testing.T) {
	t.Parallel()
	archive := fakeGoArchive(t)
	files := map[string]string{
		"internal/devtools/tools.toml": "[tools]\ngo = \"1.0.0\"\n",
		"ubuntu/guest/mise/mise.lock":  goLock("1.0.0", sumOf(archive), "linux-x64"),
		"macos/mise/mise.lock":         goLock("1.0.0", sumOf(archive), "macos-arm64"),
	}
	downloads := map[string]string{"go1.0.0.linux-x64.tar.gz": archive}
	for _, c := range []struct {
		name, os, arch, tools, lock, want string
	}{
		{"an Intel Mac", "Darwin", "x86_64", "", "", "mise's locks pin no Go for darwin-amd64"},
		{"a platform the lock lacks", "Linux", "aarch64", "", "", "ubuntu/guest/mise/mise.lock holds no go 1.0.0 for linux-arm64"},
		{"a version the lock lacks", "Linux", "x86_64", "[tools]\ngo = \"2.0.0\"\n", "", "holds no go 2.0.0 for linux-x64"},
		{"no pin of go", "Linux", "x86_64", "[tools]\nnode = \"2.0.0\"\n", "", "internal/devtools/tools.toml pins no go"},
		{"another sum", "Linux", "x86_64", "", goLock("1.0.0", ones, "linux-x64"), "does not match the SHA-256 pinned in ubuntu/guest/mise/mise.lock"},
	} {
		t.Run(c.name, func(t *testing.T) {
			tree := merged(files, nil)
			if c.tools != "" {
				tree["internal/devtools/tools.toml"] = c.tools
			}
			if c.lock != "" {
				tree["ubuntu/guest/mise/mise.lock"] = c.lock
			}
			root := runTree(t, tree, downloads)
			out, _, err := runTool(t, root, c.os, c.arch, "go")
			if err == nil || !strings.Contains(out, c.want) {
				t.Errorf("run: %v: %s; want a failure that says %q", err, out, c.want)
			}
			if _, err := os.Stat(filepath.Join(root, ".cache/tools/go-1.0.0")); err == nil {
				t.Error("a failed run left Go in the cache")
			}
		})
	}
}

func TestRunTakesTheSchemaAtItsToolsPin(t *testing.T) {
	t.Parallel()
	gate := "lazygit-schema internal/l/tools.toml#github:o/l v{version} all https://example.com/{tag}/config.json - " + sumOf("schema") + "\n"
	for name, tools := range map[string]string{
		"a key":   "[tools]\n\"github:o/l\" = \"1.0.0\"\n\"github:o/lx\" = \"2.0.0\"\n",
		"a table": "[tools]\nx = \"2.0.0\"\n\n[tools.\"github:o/l\"]\nbin = \"l\"\nversion = \"1.0.0\"\n",
	} {
		t.Run(name, func(t *testing.T) {
			root := runTree(t, map[string]string{gatePinsFile: gate, "internal/l/tools.toml": tools},
				map[string]string{"config.json": "schema"})
			out, urls, err := runTool(t, root, "Linux", "x86_64", "lazygit-schema")
			if err != nil {
				t.Fatalf("run: %v: %s", err, out)
			}
			if want := filepath.Join(root, ".cache/tools/lazygit-schema-1.0.0/config.json"); lastLine(out) != want {
				t.Errorf("run printed %q; want %s", out, want)
			}
			if want := "https://example.com/v1.0.0/config.json"; len(urls) != 1 || urls[0] != want {
				t.Errorf("run fetched %q; want %s", urls, want)
			}
		})
	}
	root := runTree(t, map[string]string{gatePinsFile: gate, "internal/l/tools.toml": "[tools]\nx = \"1.0.0\"\n"}, nil)
	if out, _, err := runTool(t, root, "Linux", "x86_64", "lazygit-schema"); err == nil || !strings.Contains(out, "internal/l/tools.toml pins no github:o/l, which lazygit-schema follows") {
		t.Errorf("run of a tool the file lacks: %v: %s; want a failure that names both", err, out)
	}
}

// lastLine returns the last line of out, which may hold the script's notes first.
func lastLine(out string) string {
	lines := strings.Split(strings.TrimSpace(out), "\n")
	return lines[len(lines)-1]
}
