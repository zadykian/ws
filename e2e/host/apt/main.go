// Command apt moves the host job's apt packages between the cache's entry in $RUNNER_TEMP/apt and
// the runner. It runs as the runner's user, and by sudo where root's directories need it. The
// entry holds two parts: archives, the host's own packages, and store, its apt cache's, which
// holds main's.
//
// give hands a restored entry's parts to apt and to acng. keep copies both back for the save, and
// writes the entry's key to GITHUB_OUTPUT. The key hashes the packages' paths and sizes, so a run
// that downloaded nothing saves nothing, and a change of the cache's indexes alone saves none. A
// failed or hung expiry costs the save a warning alone.
//
//	apt give | keep
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

// The directories of the host's packages, of acng's store and of its daily expiry.
const (
	archives = "/var/cache/apt/archives"
	store    = "/var/cache/apt-cacher-ng"
	expiry   = "/etc/cron.daily/apt-cacher-ng"
)

func main() {
	var err error
	switch {
	case len(os.Args) == 2 && os.Args[1] == "give":
		err = give(filepath.Join(os.Getenv("RUNNER_TEMP"), "apt"))
	case len(os.Args) == 2 && os.Args[1] == "keep":
		err = keep(filepath.Join(os.Getenv("RUNNER_TEMP"), "apt"), os.Getenv("GITHUB_OUTPUT"))
	default:
		_, _ = fmt.Fprintln(os.Stderr, "usage: apt give | keep")
		os.Exit(2)
	}
	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, "apt:", err)
		os.Exit(1)
	}
}

// give hands the entry in dir to apt and to acng.
func give(dir string) error {
	debs, err := filepath.Glob(filepath.Join(dir, "archives", "*.deb"))
	if err != nil {
		return err
	}
	if len(debs) > 0 {
		if err := run(slices.Concat([]string{"sudo", "cp", "-t", archives}, debs)...); err != nil {
			return err
		}
	}
	if !isDir(filepath.Join(dir, "store")) {
		return nil
	}
	// The store's user is made first, as a store restored as root stays root's. The postinst's own
	// flags, so that the package takes this user as its own.
	for _, args := range [][]string{
		{"sudo", "adduser", "--quiet", "--system", "--group", "--no-create-home", "--home", store, "apt-cacher-ng"},
		{"sudo", "cp", "-a", filepath.Join(dir, "store"), store},
		{"sudo", "chown", "-R", "apt-cacher-ng:apt-cacher-ng", store},
		{"sudo", "find", store, "-type", "d", "-exec", "chmod", "2755", "{}", "+"},
	} {
		if err := run(args...); err != nil {
			return err
		}
	}
	return nil
}

// keep copies the host's packages and acng's store into dir, and writes the entry's key to output.
func keep(dir, output string) error {
	if err := run("sudo", "apt-get", "autoclean"); err != nil {
		return err
	}
	if info, err := os.Stat(expiry); err == nil && info.Mode().IsRegular() {
		if err := run("sudo", "timeout", "300", "sh", expiry); err != nil {
			fmt.Println("::warning::acng's expiry failed; the store is kept whole")
		}
	}
	if err := os.RemoveAll(dir); err != nil { //nolint:gosec // the runner's temp, which Actions names
		return err
	}
	if err := os.MkdirAll(filepath.Join(dir, "archives"), 0o755); err != nil { //nolint:gosec // the cache action reads it
		return err
	}
	debs, err := filepath.Glob(filepath.Join(archives, "*.deb"))
	if err != nil {
		return err
	}
	if len(debs) > 0 {
		if err := run(slices.Concat([]string{"cp", "-t", filepath.Join(dir, "archives")}, debs)...); err != nil {
			return err
		}
	}
	if isDir(store) {
		if err := run("sudo", "cp", "-a", store, filepath.Join(dir, "store")); err != nil {
			return err
		}
	}
	if err := run("sudo", "chown", "-R", fmt.Sprintf("%d:%d", os.Getuid(), os.Getgid()), dir); err != nil {
		return err
	}
	key, err := entryKey(dir)
	if err != nil {
		return err
	}
	if key == "" {
		fmt.Println("::notice::apt kept no package, so no save")
		return nil
	}
	f, err := os.OpenFile(output, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644) //nolint:gosec // Actions' own file
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(f, "key=%s\n", key)
	return errors.Join(err, f.Close())
}

// entryKey gives the entry's key: host-apt- and 16 hex digits of a SHA-256. It hashes a line a
// package, its path under dir and its size, in sorted order. Empty is no package, so no save.
func entryKey(dir string) (string, error) {
	var lines []string
	for _, part := range []string{"archives", "store"} {
		//nolint:gosec // the entry's own parts, under the runner's temp
		err := filepath.WalkDir(filepath.Join(dir, part), func(path string, d fs.DirEntry, err error) error {
			// A part that is missing or cannot be read holds no package, as find's errors were
			// dropped, and so does a file gone since the walk read its directory.
			if err != nil || !strings.HasSuffix(d.Name(), ".deb") {
				return nil
			}
			info, err := d.Info()
			if err != nil {
				return nil
			}
			rel, err := filepath.Rel(dir, path)
			if err != nil {
				return err
			}
			lines = append(lines, fmt.Sprintf("%s %d\n", rel, info.Size()))
			return nil
		})
		if err != nil {
			return "", err
		}
	}
	if len(lines) == 0 {
		return "", nil
	}
	slices.Sort(lines)
	sum := sha256.Sum256([]byte(strings.Join(lines, "")))
	return "host-apt-" + hex.EncodeToString(sum[:])[:16], nil
}

// isDir holds where path is a directory.
func isDir(path string) bool {
	info, err := os.Stat(path) //nolint:gosec // the entry's store or acng's
	return err == nil && info.IsDir()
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
