package effect_test

import (
	"context"
	"errors"
	"io/fs"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

const runDir = "/run/ws-test"

var secretFiles = []effect.SecretFile{{Name: "a.key", Data: []byte("first")}, {Name: "b.key", Data: []byte("second")}}

// endedMachine records whether each root command ran on a context that had ended.
type endedMachine struct {
	*effecttest.Machine
	ended []bool
}

func (e *endedMachine) RunRoot(ctx context.Context, name string, args ...string) ([]byte, error) {
	e.ended = append(e.ended, ctx.Err() != nil)
	return e.Machine.RunRoot(ctx, name, args...)
}

func TestWithSecretDirGivesFreshDirectoryAndFilesWhileFRuns(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Dirs[runDir] = 0o755
	m.Files[runDir+"/old.key"] = []byte("left by a killed run")
	var seen map[string]string
	var dirMode, fileMode fs.FileMode
	err := effect.WithSecretDir(t.Context(), m, runDir, secretFiles, func() error {
		seen = map[string]string{}
		for path, data := range m.Files {
			seen[path] = string(data)
		}
		dirMode, fileMode = m.Dirs[runDir], m.Modes[runDir+"/a.key"]
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{runDir + "/a.key": "first", runDir + "/b.key": "second"}
	if len(seen) != len(want) || seen[runDir+"/a.key"] != "first" || seen[runDir+"/b.key"] != "second" {
		t.Errorf("f saw %q, want %q alone", seen, want)
	}
	if dirMode != 0o700 || fileMode != 0o600 {
		t.Errorf("directory %o and file %o, want 700 and 600", dirMode, fileMode)
	}
	if _, left := m.Dirs[runDir]; left || len(m.Files) != 0 {
		t.Errorf("left %v and %q", m.Dirs, m.Files)
	}
	wantCalls := []string{"root rm -rf -- " + runDir, "mkdir " + runDir + " 700",
		"write root " + runDir + "/a.key 600", "write root " + runDir + "/b.key 600", "root rm -rf -- " + runDir}
	if !slices.Equal(m.Calls, wantCalls) {
		t.Errorf("calls %q, want %q", m.Calls, wantCalls)
	}
}

func TestWithSecretDirRemovesTheDirectoryWhereFFailsAndKeepsItsError(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	boom := errors.New("boom")
	if err := effect.WithSecretDir(t.Context(), m, runDir, secretFiles, func() error { return boom }); !errors.Is(err, boom) {
		t.Errorf("error = %v, want boom", err)
	}
	if _, left := m.Dirs[runDir]; left || len(m.Files) != 0 {
		t.Errorf("left %v and %q", m.Dirs, m.Files)
	}
}

func TestWithSecretDirRemovesTheDirectoryWhereTheContextEnds(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	m := &endedMachine{Machine: effecttest.NewMachine()}
	err := effect.WithSecretDir(ctx, m, runDir, secretFiles, func() error { cancel(); return ctx.Err() })
	if !errors.Is(err, context.Canceled) {
		t.Errorf("error = %v, want the context's end", err)
	}
	if !slices.Equal(m.ended, []bool{false, false}) || m.Calls[len(m.Calls)-1] != "root rm -rf -- "+runDir {
		t.Errorf("root commands on ended contexts %v, calls %q; want the last removal on a live context", m.ended, m.Calls)
	}
}

func TestWithSecretDirStopsWhereALeftoverCannotBeRemoved(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Results["rm -rf -- "+runDir] = effecttest.Result{Err: errors.New("sudo: a password is required")}
	err := effect.WithSecretDir(t.Context(), m, runDir, secretFiles, func() error { t.Fatal("f ran"); return nil })
	if err == nil || !strings.Contains(err.Error(), "sudo rm -rf -- "+runDir) {
		t.Errorf("error = %v, want the leftover's removal named, as by hand", err)
	}
	if !slices.Equal(m.Calls, []string{"root rm -rf -- " + runDir}) {
		t.Errorf("calls %q, want the leftover's removal alone", m.Calls)
	}
}

// secondRemovalFails fails the second removal of the directory, the one after f.
type secondRemovalFails struct {
	*effecttest.Machine
	removals int
}

func (s *secondRemovalFails) RunRoot(ctx context.Context, name string, args ...string) ([]byte, error) {
	if name == "rm" {
		if s.removals++; s.removals == 2 {
			return nil, errors.New("sudo: a password is required")
		}
	}
	return s.Machine.RunRoot(ctx, name, args...)
}

func TestWithSecretDirJoinsTheFinalRemovalsFailure(t *testing.T) {
	t.Parallel()
	boom := errors.New("boom")
	for _, fErr := range []error{nil, boom} {
		m := &secondRemovalFails{Machine: effecttest.NewMachine()}
		err := effect.WithSecretDir(t.Context(), m, runDir, secretFiles, func() error { return fErr })
		if err == nil || !strings.Contains(err.Error(), "sudo rm -rf -- "+runDir) || (fErr != nil && !errors.Is(err, fErr)) {
			t.Errorf("f's error %v: error = %v, want it with the removal named, as by hand", fErr, err)
		}
	}
}

func TestWithSecretDirRefusesANameThatLeavesTheDirectory(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"..", ".", "", "../x", "/etc/x", "sub/x"} {
		m := effecttest.NewMachine()
		err := effect.WithSecretDir(t.Context(), m, runDir, []effect.SecretFile{{Name: name, Data: []byte("s")}},
			func() error { t.Fatal("f ran"); return nil })
		if err == nil || len(m.Calls) != 0 || len(m.Files) != 0 {
			t.Errorf("name %q: error %v, calls %q, files %q; want a refusal before any change", name, err, m.Calls, m.Files)
		}
	}
}

func TestWithSecretDirKeepsNoContentInItsErrors(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Results["rm -rf -- "+runDir] = effecttest.Result{}
	boom := errors.New("write failed")
	err := effect.WithSecretDir(t.Context(), failingWrite{m, boom}, runDir, secretFiles, func() error { return nil })
	if !errors.Is(err, boom) || strings.Contains(err.Error(), "first") {
		t.Errorf("error = %v, want the write's error with no content", err)
	}
}

type failingWrite struct {
	*effecttest.Machine
	err error
}

func (f failingWrite) WriteRootFile(string, []byte, fs.FileMode) error { return f.err }

// The user's variant runs each step as the user: no sudo, and files that the user owns.
func TestWithUserSecretDirAsksNoRoot(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Results["rm -rf -- "+runDir] = effecttest.Result{}
	var fileMode fs.FileMode
	err := effect.WithUserSecretDir(t.Context(), m, runDir, secretFiles, func() error {
		fileMode = m.Modes[runDir+"/a.key"]
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	wantCalls := []string{"run rm -rf -- " + runDir, "mkdir " + runDir + " 700",
		"write " + runDir + "/a.key 600", "write " + runDir + "/b.key 600", "run rm -rf -- " + runDir}
	if !slices.Equal(m.Calls, wantCalls) || fileMode != 0o600 || len(m.Root) != 0 {
		t.Errorf("calls %q, file %o, root's %v; want %q, 600 and none of root's", m.Calls, fileMode, m.Root, wantCalls)
	}
	m.Results["rm -rf -- "+runDir] = effecttest.Result{Err: errors.New("exit status 1")}
	err = effect.WithUserSecretDir(t.Context(), m, runDir, secretFiles, func() error { t.Fatal("f ran"); return nil })
	if err == nil || strings.Contains(err.Error(), "sudo") || !strings.Contains(err.Error(), "by rm -rf -- "+runDir) {
		t.Errorf("error = %v, want the removal by hand with no sudo", err)
	}
}
