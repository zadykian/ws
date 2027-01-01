package kind

import (
	"crypto/sha256"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

const binaryPath = "/usr/local/sbin/x"

// binarySpecText pins a 1.2 whose amd64 file is the body "bin", and whose arm64 file is "arm".
var binarySpecText = fmt.Sprintf("[binary.x]\nversion = \"1.2\"\nurl = \"https://x/v{version}/x-{arch}\"\npath = %q\n"+
	"sha256 = { amd64 = \"%x\", arm64 = \"%x\" }\n", binaryPath, sha256.Sum256([]byte("bin")), sha256.Sum256([]byte("arm")))

// binaryMachine serves the bodies of both architectures, on a machine of dpkg's arch.
func binaryMachine(m *effecttest.Machine, arch, body string) {
	m.Results["dpkg --print-architecture"] = effecttest.Result{Out: []byte(arch + "\n")}
	m.Pages["https://x/v1.2/x-amd64"] = []byte(body)
	m.Pages["https://x/v1.2/x-arm64"] = []byte("arm")
}

func TestBinaryDownloadsByTheArchsSum(t *testing.T) {
	t.Parallel()
	e, m, _, _ := testEnv()
	binaryMachine(m, "arm64", "bin")
	units := loadOne(t, e, binarySpecText, nil)
	if err := applyOnce(t, units[0].Step); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(m.Calls, "download https://x/v1.2/x-arm64") || string(m.Files[binaryPath]) != "arm" {
		t.Errorf("calls = %q, file %q, want the arm64 file", m.Calls, m.Files[binaryPath])
	}
}

func TestBinaryWrongSumLeavesNoFile(t *testing.T) {
	t.Parallel()
	e, m, _, _ := testEnv()
	binaryMachine(m, "amd64", "not the pinned file")
	err := applyOnce(t, loadOne(t, e, binarySpecText, nil)[0].Step)
	if err == nil || !strings.Contains(err.Error(), "SHA-256") {
		t.Errorf("apply = %v, want a wrong SHA-256", err)
	}
	if _, ok := m.Files[binaryPath]; ok {
		t.Errorf("file %s exists after a refused download", binaryPath)
	}
}

func TestBinaryCurrentPlansNothing(t *testing.T) {
	t.Parallel()
	e, m, _, _ := testEnv()
	binaryMachine(m, "amd64", "bin")
	units := loadOne(t, e, binarySpecText, nil)
	if got := headlines(t, units[0].Step); len(got) == 0 {
		t.Fatal("plan of a missing file is empty, want a download")
	}
	if err := applyOnce(t, units[0].Step); err != nil {
		t.Fatal(err)
	}
	if got := headlines(t, units[0].Step); got != nil {
		t.Errorf("plan of the current file = %q, want none", got)
	}
}

func TestBinaryAllForEveryArch(t *testing.T) {
	t.Parallel()
	e, m, _, _ := testEnv()
	m.Pages["https://x/v1.2/x-all"] = []byte("bin")
	spec := fmt.Sprintf("[binary.x]\nversion = \"1.2\"\nurl = \"https://x/v{version}/x-{arch}\"\npath = %q\nsha256 = { all = \"%x\" }\n",
		binaryPath, sha256.Sum256([]byte("bin")))
	if err := applyOnce(t, loadOne(t, e, spec, nil)[0].Step); err != nil {
		t.Fatal(err)
	}
	if slices.Contains(m.Calls, "run dpkg --print-architecture") || string(m.Files[binaryPath]) != "bin" {
		t.Errorf("calls = %q, want the shared file with no architecture read", m.Calls)
	}
}

func TestBinaryIsRootsAt755(t *testing.T) {
	t.Parallel()
	e, m, _, _ := testEnv()
	binaryMachine(m, "amd64", "bin")
	if err := applyOnce(t, loadOne(t, e, binarySpecText, nil)[0].Step); err != nil {
		t.Fatal(err)
	}
	if got, err := m.RootAttrs(binaryPath); err != nil || got.Mode != 0o755 || got.UID != 0 {
		t.Errorf("attrs = %+v, %v; want mode 755, root's", got, err)
	}
}

func TestBinaryRefusesARelativePath(t *testing.T) {
	t.Parallel()
	e, _, _, _ := testEnv()
	for _, p := range []string{"bin/x", "/usr/../x", "/", "/usr/local/"} {
		spec := strings.Replace(binarySpecText, binaryPath, p, 1)
		if _, err := Load(e, tree(map[string]string{"r/units.toml.tmpl": spec})); err == nil || !strings.Contains(err.Error(), "clean absolute path") {
			t.Errorf("load with path %q = %v, want a clean absolute path asked", p, err)
		}
	}
}

func TestBinaryRefusesABadSum(t *testing.T) {
	t.Parallel()
	e, _, _, _ := testEnv()
	for spec, want := range map[string]string{
		"[binary.x]\nversion = \"1\"\nurl = \"https://u\"\npath = \"/x\"\n":                             "a sha256 for each",
		"[binary.x]\nversion = \"1\"\nurl = \"https://u\"\npath = \"/x\"\nsha256 = { amd64 = \"X\" }\n": "64 lowercase hex",
	} {
		if _, err := Load(e, tree(map[string]string{"r/units.toml.tmpl": spec})); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("load of\n%s= %v, want %q", spec, err, want)
		}
	}
}

func TestBinaryRefusesAnHTTPURL(t *testing.T) {
	t.Parallel()
	e, _, _, _ := testEnv()
	spec := strings.Replace(binarySpecText, "https://", "http://", 1)
	if _, err := Load(e, tree(map[string]string{"r/units.toml.tmpl": spec})); err == nil || !strings.Contains(err.Error(), "is no https URL") {
		t.Errorf("load with an http url = %v, want https asked", err)
	}
}
