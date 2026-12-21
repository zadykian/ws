package install

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zadykian/ws/internal/e2e"
)

// miserc is the file that setup writes for mise, which ws update reads for its side.
const miserc = "/etc/mise/miserc.toml"

// updater runs ws update against the releases that url serves from tmp/serve. The stubs that it
// serves append each call of ubuntu guest setup to log.
type updater struct {
	tmp, url, log string
}

// machine is what TestUpdate deletes as it ends: ws and its downloads in bin, and the miserc. Its
// guard's test puts both in a scratch directory.
type machine struct {
	bin, miserc string
}

// guard refuses a machine that the update's cases may not change, and else registers the cleanup
// that deletes ws, its downloads and the miserc as t ends. A refused run thus keeps the machine's
// ws. getenv reads the environment, and root is the tree, which must be clean.
func (m machine) guard(t *testing.T, getenv func(string) string, root string) error {
	t.Helper()
	if err := refuse(getenv); err != nil {
		return err
	}
	if _, err := os.Stat(m.miserc); err == nil {
		return fmt.Errorf("%s exists: this machine has run a setup", m.miserc)
	}
	if got := e2e.Run(t.Context(), "uname", "-m").Text(); got != "x86_64" {
		return fmt.Errorf("the builds are for linux amd64, and this is %s", got)
	}
	status := e2e.Run(t.Context(), "git", "-C", root, "status", "--porcelain")
	if err := status.Exits(0); err != nil {
		return err
	}
	if status.Stdout != "" {
		return errors.New("the tree is not clean: the builds would say +dirty")
	}
	e2e.Cleanup(t, cleanupBound, func(ctx context.Context) {
		left, _ := filepath.Glob(filepath.Join(m.bin, ".ws.*"))
		_ = run(ctx, asRoot(append([]string{"rm", "-f", filepath.Join(m.bin, "ws"), m.miserc}, left...)...)...)
		_ = run(ctx, asRoot("rmdir", filepath.Dir(m.miserc))...)
	})
	return nil
}

// TestARefusedUpdateDeletesNothing runs the update's guard with no runner and no spare machine, on
// a scratch directory in place of /usr/local/bin. The guard refuses, and the cleanup that deletes
// ws must not have come.
func TestARefusedUpdateDeletesNothing(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	for _, name := range []string{"ws", ".ws.1"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("stand-in\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	m := machine{bin: dir, miserc: filepath.Join(dir, "mise", "miserc.toml")}
	t.Run("refused", func(t *testing.T) {
		if err := m.guard(t, func(string) string { return "" }, dir); err == nil {
			t.Error("a run with no runner and no spare machine went through")
		}
	})
	for _, name := range []string{"ws", ".ws.1"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Errorf("a refused run deleted the machine's %s: %v", name, err)
		}
	}
}

// builds builds this tree's ws as tmp/builds/NAME, for each release that a case installs and for a
// trial. It builds in a copy of the tree at root, which holds one commit.
func (up updater) builds(ctx context.Context, root string) error {
	src := filepath.Join(up.tmp, "src")
	if err := os.MkdirAll(filepath.Join(up.tmp, "builds"), 0o750); err != nil {
		return err
	}
	if err := os.MkdirAll(src, 0o750); err != nil {
		return err
	}
	// src is HEAD in a repository of its own, for the tags: a release's run holds one at HEAD
	// already.
	tree := e2e.Run(ctx, "git", "-C", root, "archive", "HEAD")
	if err := tree.Exits(0); err != nil {
		return err
	}
	if err := (e2e.Cmd{Args: []string{"tar", "-x", "-C", src}, Stdin: strings.NewReader(tree.Stdout)}).Run(ctx).Exits(0); err != nil {
		return err
	}
	for _, args := range [][]string{
		{"init", "-q"},
		{"add", "-A"},
		{"-c", "user.name=ws", "-c", "user.email=ws@localhost", "-c", "commit.gpgsign=false", "commit", "-q", "-m", "tree"},
	} {
		if err := run(ctx, append([]string{"git", "-C", src}, args...)...); err != nil {
			return err
		}
	}
	// The build shares this tree's .cache, with the pinned Go in it. The link is excluded, as git's
	// ignore of a directory does not match a link: else the build is +dirty and prints another
	// version.
	if err := os.MkdirAll(filepath.Join(root, ".cache"), 0o750); err != nil {
		return err
	}
	if err := os.Symlink(filepath.Join(root, ".cache"), filepath.Join(src, ".cache")); err != nil {
		return err
	}
	exclude, err := os.OpenFile(filepath.Join(src, ".git", "info", "exclude"), os.O_APPEND|os.O_WRONLY, 0) //nolint:gosec // the copy's own file
	if err != nil {
		return err
	}
	if _, err := exclude.WriteString("/.cache\n"); err != nil {
		_ = exclude.Close()
		return err
	}
	if err := exclude.Close(); err != nil {
		return err
	}
	for _, tag := range []string{"v0.1.0", "v2.0.0", "v0.4.0-rc.1", ""} {
		if err := up.build(ctx, src, tag); err != nil {
			return err
		}
	}
	return nil
}

// build builds src's ws as tmp/builds/TAG, with src's commit tagged tag while it builds, so that ws
// prints tag. An empty tag builds tmp/builds/trial, which prints a pseudo-version, as a trial's
// build does.
func (up updater) build(ctx context.Context, src, tag string) error {
	name := tag
	if tag == "" {
		name = "trial"
	} else if err := run(ctx, "git", "-C", src, "tag", tag); err != nil {
		return err
	}
	out := filepath.Join(up.tmp, "builds", name)
	build := e2e.Cmd{Args: []string{filepath.Join(src, ".tools", "build"), "linux", "amd64", out}, Bound: buildBound}
	if err := build.Run(ctx).Exits(0); err != nil {
		return err
	}
	if tag == "" {
		return nil
	}
	if err := run(ctx, "git", "-C", src, "tag", "-d", tag); err != nil {
		return err
	}
	if err := e2e.Equal(e2e.Run(ctx, out, "version").Text(), tag); err != nil {
		return fmt.Errorf("the build of %s prints another version: %w", tag, err)
	}
	return nil
}

// releases writes the stubs of the releases, one whose sums are not its file's among them, and
// makes v0.2.0 the latest.
func (up updater) releases() error {
	for _, release := range []string{"v0.2.0", "v0.4.0-rc.1", "v0.5.0"} {
		if err := up.stub(release); err != nil {
			return err
		}
	}
	zeros := strings.Repeat("0", 64) + "  ws-linux-amd64\n"
	if err := os.WriteFile(filepath.Join(up.tmp, "serve", "download", "v0.5.0", "ws.sha256"), []byte(zeros), 0o600); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(up.tmp, "serve", "latest"), []byte("v0.2.0\n"), 0o600)
}

// stub makes the release's directory with a stub of ws and its ws.sha256. The stub prints the
// release as its version, and logs a call of ubuntu's setup.
func (up updater) stub(release string) error {
	dir := filepath.Join(up.tmp, "serve", "download", release)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return err
	}
	text := fmt.Sprintf("#!/bin/sh\ncase $1 in\nversion) echo %s ;;\nubuntu) echo \"%s $*\" >>%s ;;\nesac\n", release, release, up.log)
	if err := os.WriteFile(filepath.Join(dir, "ws-linux-amd64"), []byte(text), 0o755); err != nil { //nolint:gosec // a stub of ws, as a release serves it
		return err
	}
	sum := sha256.Sum256([]byte(text))
	line := hex.EncodeToString(sum[:]) + "  ws-linux-amd64\n"
	return os.WriteFile(filepath.Join(dir, "ws.sha256"), []byte(line), 0o600)
}

// install makes the build the machine's ws, as install.sh does, and clears the setups that the log
// holds.
func (up updater) install(ctx context.Context, build string) error {
	if err := run(ctx, asRoot("install", "-o", "0", "-g", "0", "-m", "0755", filepath.Join(up.tmp, "builds", build), bin+"/.ws.case")...); err != nil {
		return err
	}
	if err := run(ctx, asRoot("mv", "-f", bin+"/.ws.case", ws)...); err != nil {
		return err
	}
	return os.WriteFile(up.log, nil, 0o600)
}

// update runs ws update with args as root, against the served releases.
func (up updater) update(ctx context.Context, args ...string) e2e.Result {
	return e2e.Run(ctx, asRoot(append([]string{"env", "WS_RELEASES_URL=" + up.url, ws, "update"}, args...)...)...)
}

// setups fails unless the log holds the lines of want, the calls of ubuntu guest setup so far.
func (up updater) setups(want string) error {
	got, err := os.ReadFile(up.log)
	if err != nil {
		return err
	}
	if err := e2e.Equal(strings.TrimRight(string(got), "\n"), want); err != nil {
		return fmt.Errorf("the setups are not the ones wanted: %w", err)
	}
	return nil
}

// isWs fails unless /usr/local/bin/ws is root's, 0755, and prints want as ws version.
func isWs(ctx context.Context, want string) error {
	mode := e2e.Run(ctx, asRoot("stat", "-c", "%u:%g %a", ws)...)
	if err := e2e.Equal(mode.Text(), "0:0 755"); err != nil {
		return fmt.Errorf("ws is not 0:0 and 755: %w", err)
	}
	if err := e2e.Equal(e2e.Run(ctx, ws, "version").Text(), want); err != nil {
		return fmt.Errorf("ws is not %s: %w", want, err)
	}
	return nil
}

// writeMiserc makes this machine one that has run the guest's setup, as setup writes the file.
func writeMiserc(ctx context.Context) error {
	if err := run(ctx, asRoot("mkdir", "-p", filepath.Dir(miserc))...); err != nil {
		return err
	}
	text := "env = [\"ws\"]\n[env_sets]\nws = [\"guest\"]\n"
	return e2e.Cmd{Args: asRoot("tee", miserc), Stdin: strings.NewReader(text)}.Run(ctx).Exits(0)
}
