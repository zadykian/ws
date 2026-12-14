package main

import (
	"archive/tar"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/klauspost/compress/zstd"

	"github.com/zadykian/ws/internal/setup"
)

// fakeMise writes a script that stands in for mise. It prints the JSON that outdated holds for
// MISE_ENV. It writes a line a run to the log it returns: its args, MISE_LOCKED and the names of
// its environment, less those that sh sets of its own.
func fakeMise(t *testing.T, outdated map[string]string) (string, string) {
	t.Helper()
	dir := t.TempDir()
	for env, out := range outdated {
		if err := os.WriteFile(filepath.Join(dir, env+".json"), []byte(out), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	log := filepath.Join(dir, "log")
	script := "#!/bin/sh\n" +
		"printf '%s|%s|%s|' \"$MISE_ENV\" \"$*\" \"${MISE_LOCKED-}\" >>" + log + "\n" +
		"env | sed -n 's/^\\([A-Z_]*\\)=.*/\\1/p' | grep -vx -e PWD -e OLDPWD -e SHLVL -e _ | sort | tr '\\n' ' ' >>" + log + "\n" +
		"echo >>" + log + "\n" +
		"case \"$*\" in *outdated*) cat " + dir + "/\"$MISE_ENV\".json 2>/dev/null || echo '{}' ;; esac\n"
	bin := filepath.Join(dir, "mise")
	if err := os.WriteFile(bin, []byte(script), 0o700); err != nil { //nolint:gosec // G306: the stand-in runs as a program
		t.Fatal(err)
	}
	return bin, log
}

func TestBumpToolFailsOnAnotherPin(t *testing.T) {
	lines := []string{"[tools]", `go = "1.27.3"`, "", "[env]", `x = "1.27.3"`}
	if _, err := bumpTool(lines, "go", "1.26.0", "1.28.0"); err == nil {
		t.Error("bumpTool of a pin the file lacks passed")
	}
	if _, err := bumpTool(lines, "x", "1.27.3", "1.28.0"); err == nil {
		t.Error("bumpTool outside [tools] passed")
	}
}

// miseArchive returns a .tar.zst that holds mise/bin/mise with the content bin.
func miseArchive(t *testing.T, bin string) []byte {
	t.Helper()
	var raw bytes.Buffer
	tw := tar.NewWriter(&raw)
	for _, f := range []struct{ name, body string }{{"mise/README.md", "x"}, {"mise/bin/mise", bin}} {
		if err := tw.WriteHeader(&tar.Header{Name: f.name, Mode: 0o755, Size: int64(len(f.body)), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(f.body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	zw, err := zstd.NewWriter(&out)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := zw.Write(raw.Bytes()); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func TestFetchMiseChecksTheArchiveBeforeItUnpacks(t *testing.T) {
	target, err := miseTarget()
	if err != nil {
		t.Skip(err)
	}
	archive := miseArchive(t, "the binary")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(archive) }))
	t.Cleanup(srv.Close)
	sum := sha256.Sum256(archive)
	for _, c := range []struct {
		sum, err string
	}{{hex.EncodeToString(sum[:]), ""}, {strings.Repeat("0", 64), "not the pinned " + strings.Repeat("0", 64)}} {
		dir := t.TempDir()
		tr := &tree{gh: newGitHub(srv.URL+"/api", ""), mise: setup.MiseRelease{Version: "1.0.0", Sums: map[string]string{target: c.sum}}}
		bin, err := tr.fetchMiseFrom(context.Background(), target, srv.URL+"/mise.tar.zst", dir)
		if c.err != "" {
			if err == nil || !strings.Contains(err.Error(), c.err) {
				t.Errorf("fetch with a wrong sum: %v; want %q", err, c.err)
			}
			if entries, _ := os.ReadDir(dir); len(entries) != 0 {
				t.Errorf("a wrong sum left %v", entries)
			}
			continue
		}
		if err != nil || readFile(t, bin) != "the binary" {
			t.Errorf("fetch: %q, %v; want mise/bin/mise unpacked", bin, err)
		}
	}
}

func TestPinnedMiseTargets(t *testing.T) {
	for _, target := range []string{"linux-x64", "linux-arm64", "macos-arm64"} {
		if len(setup.PinnedMise.Sums[target]) != 64 {
			t.Errorf("setup.PinnedMise holds no sum for %s, a target that the tool maps", target)
		}
	}
}
