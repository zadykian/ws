// Command gocache moves Go's caches between an entry of GitHub's cache in $RUNNER_TEMP and the
// host's directories of them, root's alone. It runs as the runner's user, and by sudo where root's
// directories need it.
//
// give hands a restored entry to the host before its first setup, as root's. keep copies the
// host's caches back for the save, and writes the entry's key to GITHUB_OUTPUT. The key hashes
// the files' paths and sizes, so a run that built nothing new saves nothing.
//
//	gocache give | keep  caddy | root
//
// caddy is Caddy's build's, in caddy.BuildCaches. root is root's own, where mise builds the host's
// go: tools, gopls and xcaddy. ws sets no GOMODCACHE or GOCACHE for mise, so Go's defaults hold.
// Neither holds mise's installs, which the setup would then skip.
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/zadykian/ws/ubuntu/roles/caddy"
)

// sumdb is where Go's module cache keeps the checksum database's tiles and lookups. They grow with
// the database alone and change no build, so the key leaves them out.
const sumdb = "mod/cache/download/sumdb"

// entry is one entry of GitHub's cache: its directory under $RUNNER_TEMP, its key's prefix, and
// the host's directories that it holds.
type entry struct {
	dir    string
	prefix string
	parts  []part
}

// part is a directory of the host, root's, held at sub of its entry, "." the entry itself. mode
// is the one the host's setup wants of it.
type part struct {
	sub  string
	host string
	mode string
}

// entries names each entry by the argument that picks it.
var entries = map[string]entry{
	"caddy": {dir: "caddy-build", prefix: "host-caddy-", parts: []part{{".", caddy.BuildCaches, "700"}}},
	"root": {dir: "root-go", prefix: "host-root-go-", parts: []part{
		{"mod", "/root/go/pkg/mod", "755"},
		{"go-build", "/root/.cache/go-build", "755"},
	}},
}

func main() {
	e, ok := entry{}, len(os.Args) == 3
	if ok {
		e, ok = entries[os.Args[2]]
	}
	var err error
	dir := filepath.Join(os.Getenv("RUNNER_TEMP"), e.dir)
	switch {
	case ok && os.Args[1] == "give":
		err = give(e, dir)
	case ok && os.Args[1] == "keep":
		err = keep(e, dir, os.Getenv("GITHUB_OUTPUT"))
	default:
		_, _ = fmt.Fprintln(os.Stderr, "usage: gocache give | keep  caddy | root")
		os.Exit(2)
	}
	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, "gocache:", err)
		os.Exit(1)
	}
}

// give hands the entry in dir to the host, as its caches. A part that the entry lacks is left.
func give(e entry, dir string) error {
	for _, p := range e.parts {
		src := filepath.Join(dir, p.sub)
		if _, err := os.Stat(src); err != nil { //nolint:gosec // the entry, under the runner's temp
			continue
		}
		for _, args := range [][]string{
			{"sudo", "mkdir", "-p", path.Dir(p.host)},
			{"sudo", "install", "-d", "-m", p.mode, p.host},
			{"sudo", "cp", "-a", src + "/.", p.host},
			{"sudo", "chown", "-R", "0:0", p.host},
			{"sudo", "chmod", p.mode, p.host},
		} {
			if err := run(args...); err != nil {
				return err
			}
		}
	}
	return nil
}

// keep copies the host's caches into dir, and writes the entry's key to output.
func keep(e entry, dir, output string) error {
	if err := removeTree(dir); err != nil {
		return err
	}
	held := false
	for _, p := range e.parts {
		// root's home is closed to the runner's user, so sudo looks.
		if exec.Command("sudo", "test", "-d", p.host).Run() != nil { //nolint:gosec // the entry's own directory
			continue
		}
		held = true
		dst := filepath.Join(dir, p.sub)
		if err := os.MkdirAll(dst, 0o750); err != nil { //nolint:gosec // the entry, under the runner's temp
			return err
		}
		if err := run("sudo", "cp", "-a", p.host+"/.", dst); err != nil {
			return err
		}
	}
	if !held {
		fmt.Printf("::notice::The host holds none of the caches of %s, so no save\n", e.dir)
		return nil
	}
	if err := run("sudo", "chown", "-R", fmt.Sprintf("%d:%d", os.Getuid(), os.Getgid()), dir); err != nil {
		return err
	}
	key, err := entryKey(dir, e.prefix)
	if err != nil {
		return err
	}
	if key == "" {
		fmt.Printf("::notice::The caches of %s hold no file, so no save\n", e.dir)
		return nil
	}
	f, err := os.OpenFile(output, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644) //nolint:gosec // Actions' own file
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(f, "key=%s\n", key)
	return errors.Join(err, f.Close())
}

// removeTree removes dir and all it holds. Go's module cache makes its directories read-only, so
// each directory is first made writable by its owner, the runner's user.
func removeTree(dir string) error {
	//nolint:gosec // the entry, under the runner's temp
	err := filepath.WalkDir(dir, func(file string, d fs.DirEntry, err error) error {
		if err != nil || !d.IsDir() {
			return err
		}
		return os.Chmod(file, 0o700)
	})
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return os.RemoveAll(dir) //nolint:gosec // the runner's temp, which Actions names
}

// entryKey gives the entry's key: prefix and 16 hex digits of a SHA-256. It hashes a line a file,
// its path under dir and its size, in sorted order, but the checksum database's. Empty is no file,
// so no save.
func entryKey(dir, prefix string) (string, error) {
	var lines []string
	//nolint:gosec // the entry, under the runner's temp
	err := filepath.WalkDir(dir, func(file string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, file)
		if err != nil {
			return err
		}
		if d.IsDir() && filepath.ToSlash(rel) == sumdb {
			return filepath.SkipDir
		}
		if !d.Type().IsRegular() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		lines = append(lines, fmt.Sprintf("%s %d\n", filepath.ToSlash(rel), info.Size()))
		return nil
	})
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if len(lines) == 0 {
		return "", nil
	}
	slices.Sort(lines)
	sum := sha256.Sum256([]byte(strings.Join(lines, "")))
	return prefix + hex.EncodeToString(sum[:])[:16], nil
}

// run runs a command, its output the step's.
func run(args ...string) error {
	cmd := exec.Command(args[0], args[1:]...) //nolint:gosec // the step's own commands
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s: %w", strings.Join(args, " "), err)
	}
	return nil
}
