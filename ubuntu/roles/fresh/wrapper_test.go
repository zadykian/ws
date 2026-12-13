package fresh_test

import (
	"bytes"
	_ "embed"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// wrapper is the role's wrapper, which mise's config writes to /usr/local/bin/fresh.
//
//go:embed files/fresh
var wrapper []byte

// run runs the wrapper with a stub for Fresh, which prints its PID and its arguments and exits 7.
// With config, HOME holds ~/.config/fresh/config.json. The home is "~" in the output, and same
// says that the stub's PID was the wrapper's.
func run(t *testing.T, config bool) (out string, same bool, code int) {
	dir := t.TempDir()
	stub := filepath.Join(dir, "editor")
	write := func(path, body string) {
		if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body), 0o755); err != nil { //nolint:gosec // a test's stub runs
			t.Fatal(err)
		}
	}
	write(stub, "echo \"$$ editor $*\"\nexit 7\n")
	if config {
		fresh := filepath.Join(dir, ".config", "fresh")
		if err := os.MkdirAll(fresh, 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(fresh, "config.json"), []byte("{}"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	path := filepath.Join(dir, "wrapper")
	script := execLine.ReplaceAllString(string(wrapper), `exec `+stub+` "$$@"`)
	if script == string(wrapper) {
		t.Fatal("the wrapper has no exec of Fresh")
	}
	write(path, script)
	cmd := exec.CommandContext(t.Context(), "/bin/sh", path, "a", "b c") //nolint:gosec // the test's own script
	cmd.Env = []string{"PATH=" + dir, "HOME=" + dir}
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	err := cmd.Run()
	var ee *exec.ExitError
	if !errors.As(err, &ee) {
		t.Fatalf("run: %v", err)
	}
	text := strings.ReplaceAll(stdout.String(), dir, "~")
	printed, rest, _ := strings.Cut(text, " ")
	pid, err := strconv.Atoi(printed)
	if err != nil {
		t.Fatalf("out %q: no PID first", text)
	}
	return rest, pid == cmd.Process.Pid, ee.ExitCode()
}

// The wrapper becomes Fresh, with the user's config ahead of the arguments: Fresh's PID is the
// wrapper's, and nothing else is written.
func TestTheWrapperBecomesFreshWithTheUsersConfig(t *testing.T) {
	out, same, code := run(t, true)
	if want := "editor --config ~/.config/fresh/config.json a b c\n"; out != want {
		t.Errorf("out %q, want %q", out, want)
	}
	if !same || code != 7 {
		t.Errorf("same PID %v, exit %d; want the wrapper's PID and Fresh's exit", same, code)
	}
}

func TestTheWrapperPassesNoConfigWhereThereIsNone(t *testing.T) {
	if out, _, _ := run(t, false); out != "editor a b c\n" {
		t.Errorf("out %q", out)
	}
}
