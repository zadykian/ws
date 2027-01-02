package local

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect"
)

// testUser is the uid:gid of the test's user, who may not give a file to root.
func testUser() string { return fmt.Sprintf("%d:%d", os.Getuid(), os.Getgid()) }

func TestOSMachineFiles(t *testing.T) {
	t.Parallel()
	m := OSMachine{Sudo: []string{"env"}}
	path := filepath.Join(t.TempDir(), "f")
	if _, err := m.ReadFile(path); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("ReadFile of a missing file: err = %v, want fs.ErrNotExist", err)
	}
	sudoWrite := func(path string, data []byte, perm fs.FileMode) error {
		return m.sudoWrite(path, data, testUser(), perm)
	}
	for _, write := range []func(string, []byte, fs.FileMode) error{m.WriteFile, sudoWrite} {
		if err := write(path, []byte("one"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := write(path, []byte("two"), 0o640); err != nil {
			t.Fatal(err)
		}
		got, err := m.ReadFile(path)
		if err != nil || string(got) != "two" {
			t.Errorf("ReadFile = %q, %v; want two", got, err)
		}
		info, err := os.Stat(path)
		if err != nil || info.Mode().Perm() != 0o640 {
			t.Errorf("mode = %v, %v; want 0640", info.Mode(), err)
		}
	}
}

func TestOSMachineRootFiles(t *testing.T) {
	t.Parallel()
	m := OSMachine{Sudo: []string{"env"}}
	dir := t.TempDir()
	path := filepath.Join(dir, "f")
	if _, err := m.RootAttrs(path); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("RootAttrs of a missing file: err = %v, want fs.ErrNotExist", err)
	}
	if _, err := m.ReadRootFile(path); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("ReadRootFile of a missing file: err = %v, want fs.ErrNotExist", err)
	}
	if err := m.sudoWrite(path, []byte("key"), testUser(), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := m.ReadRootFile(path)
	if err != nil || string(got) != "key" {
		t.Errorf("ReadRootFile = %q, %v; want key", got, err)
	}
	attrs, err := m.RootAttrs(path)
	want := effect.Attrs{UID: os.Getuid(), GID: os.Getgid(), Mode: 0o600}
	if err != nil || attrs != want {
		t.Errorf("RootAttrs = %+v, %v; want %+v", attrs, err, want)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Errorf("the directory holds %d files, want the target alone", len(entries))
	}
	if err := (OSMachine{Sudo: []string{"false"}}).WriteRootFile(path, nil, 0o600); err == nil {
		t.Error("WriteRootFile through a failing sudo: err = nil")
	}
}

// The sudo of this test runs nothing, as the test's user may not give a file to root. It keeps the
// owner, mode, path and content that the write hands it.
func TestWriteRootFileGivesTheFileToRoot(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	log, path := filepath.Join(dir, "log"), filepath.Join(dir, "f")
	m := OSMachine{Sudo: []string{"sh", "-c", `printf '%s %s %s ' "$6" "$7" "$8" >"$0" && cat >>"$0"`, log}}
	if err := m.WriteRootFile(path, []byte("key"), 0o600); err != nil {
		t.Fatal(err)
	}
	want := "0:0 600 " + path + " key"
	if got, err := os.ReadFile(log); err != nil || string(got) != want { //nolint:gosec // a temporary path of the test
		t.Errorf("the write = %q, %v; want %q", got, err, want)
	}
}

// userReader reads root's files as the test's user, with a sudo that fails, so that a read through
// it would fail the test.
var userReader = OSMachine{Sudo: []string{"false"}, ReadAdvice: "ask root"}

func TestRootReadsRunAsTheUser(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "f")
	if err := os.WriteFile(path, []byte("text"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0o400); err != nil {
		t.Fatal(err)
	}
	attrs, err := userReader.RootAttrs(path)
	want := effect.Attrs{UID: os.Getuid(), GID: os.Getgid(), Mode: 0o400}
	if err != nil || attrs != want {
		t.Errorf("RootAttrs = %+v, %v; want %+v", attrs, err, want)
	}
	got, err := userReader.ReadRootFile(path)
	if err != nil || string(got) != "text" {
		t.Errorf("ReadRootFile = %q, %v; want text", got, err)
	}
}

// A link's own owner and mode stand for it, and a read follows it.
func TestRootReadsOfALink(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "link")
	if err := os.WriteFile(filepath.Join(dir, "f"), []byte("text"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("f", path); err != nil {
		t.Fatal(err)
	}
	link, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	want := effect.Attrs{UID: os.Getuid(), GID: os.Getgid(), Mode: link.Mode().Perm()}
	if got, err := userReader.RootAttrs(path); err != nil || got != want {
		t.Errorf("RootAttrs = %+v, %v; want the link's own, %+v", got, err, want)
	}
	if got, err := userReader.ReadRootFile(path); err != nil || string(got) != "text" {
		t.Errorf("ReadRootFile = %q, %v; want the target's text", got, err)
	}
}

func TestRootReadsMissing(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := os.Symlink("nowhere", filepath.Join(dir, "dangling")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("loop", filepath.Join(dir, "loop")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "f"), []byte("text"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"missing", "nodir/f", "dangling", "loop", "f/under"} {
		path := filepath.Join(dir, name)
		if _, err := userReader.RootAttrs(path); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("RootAttrs(%s): err = %v, want fs.ErrNotExist", name, err)
		}
		if _, err := userReader.ReadRootFile(path); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("ReadRootFile(%s): err = %v, want fs.ErrNotExist", name, err)
		}
	}
}

func TestRootReadsRefuseUnreadable(t *testing.T) {
	t.Parallel()
	if os.Geteuid() == 0 {
		t.Skip("root reads every file")
	}
	dir := filepath.Join(t.TempDir(), "closed")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "f")
	if err := os.WriteFile(path, []byte("key"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) }) //nolint:gosec // the test's own directory, searchable again so that TempDir removes it
	for name, read := range map[string]func(string) error{
		"RootAttrs":    func(p string) error { _, err := userReader.RootAttrs(p); return err },
		"ReadRootFile": func(p string) error { _, err := userReader.ReadRootFile(p); return err },
	} {
		err := read(path)
		if !errors.Is(err, fs.ErrPermission) || !strings.Contains(err.Error(), "not readable by ws's user: ask root: ") {
			t.Errorf("%s of a closed file: err = %v, want the refusal and the side's advice", name, err)
		}
	}
}
