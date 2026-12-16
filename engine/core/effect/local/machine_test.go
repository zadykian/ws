package local_test

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/local"
)

func TestOSMachineRun(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	m := local.OSMachine{Sudo: []string{"env", "WS_TEST=1"}}
	if out, err := m.Run(ctx, "echo", "hi"); err != nil || string(out) != "hi\n" {
		t.Errorf("Run = %q, %v; want hi", out, err)
	}
	if out, err := m.RunRoot(ctx, "sh", "-c", "echo $WS_TEST"); err != nil || string(out) != "1\n" {
		t.Errorf("RunRoot = %q, %v; want 1", out, err)
	}
	_, err := m.Run(ctx, "sh", "-c", "echo boom >&2; exit 3")
	if err == nil || !strings.Contains(err.Error(), "boom") {
		t.Errorf("Run of a failing command: err = %v, want its stderr", err)
	}
}

// A hook or a rebase's exec exports GIT_DIR and its kin. A command gets none of them, through sudo
// or not, and keeps the rest of ws's environment.
func TestOSMachineDropsTheVariablesThatNameARepository(t *testing.T) { //nolint:paralleltest // it changes the environment of the process
	for name, value := range map[string]string{"GIT_DIR": "/elsewhere/.git", "GIT_WORK_TREE": "/elsewhere",
		"GIT_INDEX_FILE": "/elsewhere/.git/index", "GIT_COMMON_DIR": "/elsewhere/.git", "GIT_CONFIG_COUNT": "1",
		"GIT_CONFIG_GLOBAL": "/dev/null", "WS_KEPT": "1"} {
		t.Setenv(name, value)
	}
	ctx := t.Context()
	for how, run := range map[string]func() ([]byte, error){
		"Run":            func() ([]byte, error) { return local.OSMachine{}.Run(ctx, "env") },
		"RunRoot":        func() ([]byte, error) { return local.OSMachine{Sudo: []string{}}.RunRoot(ctx, "env") },
		"Run with Stdin": func() ([]byte, error) { return local.OSMachine{Stdin: local.NoStdin}.Run(ctx, "env") },
	} {
		out, err := run()
		if err != nil {
			t.Fatalf("%s: %v", how, err)
		}
		env := strings.Split(string(out), "\n")
		for _, name := range []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_COMMON_DIR", "GIT_CONFIG_COUNT"} {
			if slices.ContainsFunc(env, func(e string) bool { return strings.HasPrefix(e, name+"=") }) {
				t.Errorf("%s passed %s on", how, name)
			}
		}
		for _, kept := range []string{"GIT_CONFIG_GLOBAL=/dev/null", "WS_KEPT=1"} {
			if !slices.Contains(env, kept) {
				t.Errorf("%s dropped %s", how, kept)
			}
		}
	}
}

func TestOSMachineRunShownAndPass(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	var stderr strings.Builder
	m := local.OSMachine{Sudo: []string{"env", "WS_TEST=1"}, Stderr: &stderr}
	if out, err := m.RunShown(ctx, false, "sh", "-c", "echo out; echo err >&2"); err != nil || string(out) != "out\n" {
		t.Errorf("RunShown = %q, %v; want out", out, err)
	}
	if stderr.String() != "err\n" {
		t.Errorf("RunShown passed %q, want err", stderr.String())
	}
	stderr.Reset()
	if err := m.Pass(ctx, true, "sh", "-c", "echo out; echo $WS_TEST >&2"); err != nil {
		t.Errorf("Pass: %v", err)
	}
	if stderr.String() != "out\n1\n" {
		t.Errorf("Pass passed %q, want out and 1", stderr.String())
	}
	if err := m.Pass(ctx, false, "false"); err == nil {
		t.Error("Pass of a failing command: no error")
	}
}

func TestOSMachineStat(t *testing.T) {
	t.Parallel()
	m := local.OSMachine{}
	dir := t.TempDir()
	sub := filepath.Join(dir, "sub")
	if err := os.Mkdir(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("sub", filepath.Join(dir, "link")); err != nil {
		t.Fatal(err)
	}
	info, err := m.Stat(sub)
	if err != nil || !info.Mode.IsDir() || info.Mode.Perm() != 0o700 || info.Link != "" {
		t.Errorf("Stat(sub) = %+v, %v; want a directory, 700", info, err)
	}
	if info, err := m.Stat(filepath.Join(dir, "link")); err != nil || info.Link != "sub" || !info.Mode.IsDir() {
		t.Errorf("Stat(link) = %+v, %v; want sub's mode and its link", info, err)
	}
	if _, err := m.Stat(filepath.Join(dir, "missing")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Stat(missing) err = %v, want ErrNotExist", err)
	}
	if info.UID != os.Getuid() || info.GID != os.Getgid() {
		t.Errorf("Stat(sub) owner = %d:%d, want %d:%d", info.UID, info.GID, os.Getuid(), os.Getgid())
	}
}

// A link whose target fails to stat for another reason than a missing file, ENOTDIR or ELOOP here,
// keeps its Link. Tests run as root, so EACCES cannot be staged.
func TestOSMachineStatKeepsALinkItCannotFollow(t *testing.T) {
	t.Parallel()
	m := local.OSMachine{}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "file"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for name, target := range map[string]string{"notdir": "file/x", "loop": "loop"} {
		if err := os.Symlink(target, filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
		info, err := m.Stat(filepath.Join(dir, name))
		if err != nil || info.Link != target || info.Mode != 0 {
			t.Errorf("Stat(%s) = %+v, %v; want its link and no mode", name, info, err)
		}
	}
}

func TestOSMachineReadDir(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "b"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if names, err := (local.OSMachine{}).ReadDir(dir); err != nil || len(names) != 1 || names[0] != "b" {
		t.Errorf("ReadDir = %v, %v; want [b]", names, err)
	}
}

func TestOSMachineMkdirChmod(t *testing.T) {
	t.Parallel()
	m := local.OSMachine{}
	dir := filepath.Join(t.TempDir(), "d")
	if err := m.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := m.Chmod(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	if info, err := m.Stat(dir); err != nil || info.Mode.Perm() != 0o750 {
		t.Errorf("Stat after Mkdir and Chmod = %+v, %v; want 750", info, err)
	}
}

func TestOSMachineRunInput(t *testing.T) {
	t.Parallel()
	m := local.OSMachine{}
	out, err := m.RunInput(context.Background(), []byte("echo $1\n"), "sh", "-s", "--", "ok")
	if err != nil || string(out) != "ok\n" {
		t.Errorf("RunInput = %q, %v; want ok", out, err)
	}
}

func TestOSMachinePassInput(t *testing.T) {
	t.Parallel()
	var stderr bytes.Buffer
	m := local.OSMachine{Stderr: &stderr}
	if err := m.PassInput(context.Background(), []byte("echo $1; echo err >&2\n"), "sh", "-s", "--", "ok"); err != nil {
		t.Fatal(err)
	}
	if got := stderr.String(); got != "ok\nerr\n" {
		t.Errorf("PassInput passed %q; want ok and err", got)
	}
}
