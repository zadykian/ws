package cli

import (
	"errors"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

// script gives the shell script of the role's spec whose text holds part.
func script(t *testing.T, role, part string) string {
	t.Helper()
	text, err := os.ReadFile(path.Join(rolesDir, role, "units.toml.tmpl")) //nolint:gosec // G304: a role's own spec
	if err != nil {
		t.Fatal(err)
	}
	for _, found := range regexp.MustCompile(`(?s)"sh", "-c", (?:'''\n(.*?)'''|'(.*?)')`).FindAllStringSubmatch(string(text), -1) {
		if s := found[1] + found[2]; strings.Contains(s, part) {
			return s
		}
	}
	t.Fatalf("no script of %s holds %q", role, part)
	return ""
}

// shell runs the script with args and gives what it prints. A script that fails would count as a
// restart due on each run.
func shell(t *testing.T, bins, script string, args ...string) string {
	t.Helper()
	c := exec.CommandContext(t.Context(), "/bin/sh", append([]string{"-c", script, "sh"}, args...)...) //nolint:gosec // G204: the role's own script
	c.Env = []string{"PATH=" + bins}
	out, err := c.Output()
	if err != nil {
		t.Errorf("sh -c %q with %q: %v", script, args, err)
	}
	return string(out)
}

// ownPID gives a PATH whose systemctl prints the PID of the test's own process, and that process's
// binary.
func ownPID(t *testing.T) (bins, self string) {
	t.Helper()
	bin := t.TempDir()
	stand := "#!/bin/sh\necho " + strconv.Itoa(os.Getpid()) + "\n"
	if err := os.WriteFile(filepath.Join(bin, "systemctl"), []byte(stand), 0o700); err != nil { //nolint:gosec // G306: a program the test runs
		t.Fatal(err)
	}
	self, err := os.Readlink("/proc/self/exe")
	if err != nil {
		t.Fatal(err)
	}
	return bin + ":/usr/bin:/bin", self
}

// dated writes a made-up file at p, of the time at.
func dated(t *testing.T, p string, at time.Time) {
	t.Helper()
	if err := errors.Join(os.WriteFile(p, []byte("made-up"), 0o600), os.Chtimes(p, at, at)); err != nil {
		t.Fatal(err)
	}
}
