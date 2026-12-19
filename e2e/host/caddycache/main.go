// Command caddycache moves Go's caches of Caddy's build between the cache's entry in
// $RUNNER_TEMP/caddy-build and the host's directory of them, root's alone. It runs as the runner's
// user, and by sudo where root's directories need it.
//
// give hands a restored entry to the host before its first setup, as root's at 0700, the mode
// that setup wants. keep copies the host's caches back for the save, and writes the entry's key to
// GITHUB_OUTPUT. The key hashes the files' paths and sizes, so a run that built nothing new saves
// nothing.
//
//	caddycache give | keep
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

func main() {
	var err error
	dir := filepath.Join(os.Getenv("RUNNER_TEMP"), "caddy-build")
	switch {
	case len(os.Args) == 2 && os.Args[1] == "give":
		err = give(dir)
	case len(os.Args) == 2 && os.Args[1] == "keep":
		err = keep(dir, os.Getenv("GITHUB_OUTPUT"))
	default:
		_, _ = fmt.Fprintln(os.Stderr, "usage: caddycache give | keep")
		os.Exit(2)
	}
	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, "caddycache:", err)
		os.Exit(1)
	}
}

// give hands the entry in dir to the host, as its caches.
func give(dir string) error {
	for _, args := range [][]string{
		{"sudo", "install", "-d", "-m", "755", path.Dir(caddy.BuildCaches)},
		{"sudo", "install", "-d", "-m", "700", caddy.BuildCaches},
		{"sudo", "cp", "-a", dir + "/.", caddy.BuildCaches},
		{"sudo", "chown", "-R", "0:0", caddy.BuildCaches},
		{"sudo", "chmod", "700", caddy.BuildCaches},
	} {
		if err := run(args...); err != nil {
			return err
		}
	}
	return nil
}

// keep copies the host's caches into dir, and writes the entry's key to output.
func keep(dir, output string) error {
	if err := os.RemoveAll(dir); err != nil { //nolint:gosec // the runner's temp, which Actions names
		return err
	}
	// Its parent is open to all, so the runner's user sees it, though it may not read it.
	if info, err := os.Stat(caddy.BuildCaches); err != nil || !info.IsDir() {
		fmt.Println("::notice::The host holds no caches of Caddy's build, so no save")
		return nil
	}
	if err := run("sudo", "cp", "-a", caddy.BuildCaches, dir); err != nil {
		return err
	}
	if err := run("sudo", "chown", "-R", fmt.Sprintf("%d:%d", os.Getuid(), os.Getgid()), dir); err != nil {
		return err
	}
	key, err := entryKey(dir)
	if err != nil {
		return err
	}
	if key == "" {
		fmt.Println("::notice::The caches of Caddy's build hold no file, so no save")
		return nil
	}
	f, err := os.OpenFile(output, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644) //nolint:gosec // Actions' own file
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(f, "key=%s\n", key)
	return errors.Join(err, f.Close())
}

// entryKey gives the entry's key: host-caddy- and 16 hex digits of a SHA-256. It hashes a line a
// file, its path under dir and its size, in sorted order, but the checksum database's. Empty is
// no file, so no save.
func entryKey(dir string) (string, error) {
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
	return "host-caddy-" + hex.EncodeToString(sum[:])[:16], nil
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
