package fresh_test

import (
	"bytes"
	_ "embed"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// tool is the name of Fresh in mise's [tools].
const tool = "github:sinelaw/fresh"

// fakePins is the role's mise.toml that the tests load: Fresh at a version of its own.
const fakePins = "[tools]\n\"" + tool + "\" = \"VERSION\"\n"

// template is the role's wrapper, a template of the path of mise's Fresh.
//
//go:embed files/fresh.tmpl
var template string

// wrapper is the wrapper that the role's unit writes to /usr/local/bin/fresh with fakePins.
var wrapper = []byte(strings.ReplaceAll(template, `{{ tool "`+tool+`" }}`, "VERSION"))

// execLine is the wrapper's exec of Fresh, with the program's path.
var execLine = regexp.MustCompile(`(?m)^exec (\S+) "\$@"$`)

// wrappers is each side's wrapper, by side. The Mac's is read as a file of the tree, as the Mac's
// side is no package that Ubuntu's imports.
func wrappers(t *testing.T) map[string][]byte {
	mac, err := os.ReadFile("../../../macos/roles/fresh/files/fresh")
	if err != nil {
		t.Fatal(err)
	}
	return map[string][]byte{"guest": wrapper, "mac": mac}
}

// run runs the wrapper w with a stub for Fresh, which prints its PID and its arguments and exits 7.
// With config, HOME holds ~/.config/fresh/config.json. The home is "~" in the output, and same
// says that the stub's PID was the wrapper's.
func run(t *testing.T, w []byte, config bool) (out string, same bool, code int) {
	dir := t.TempDir()
	stub := filepath.Join(dir, "editor")
	write := func(path, body string) {
		effecttest.WriteProgram(t, path, "#!/bin/sh\n"+body)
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
	script := execLine.ReplaceAllString(string(w), `exec `+stub+` "$$@"`)
	if script == string(w) {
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
	t.Parallel()
	for side, w := range wrappers(t) {
		out, same, code := run(t, w, true)
		if want := "editor --config ~/.config/fresh/config.json a b c\n"; out != want {
			t.Errorf("%s: out %q, want %q", side, out, want)
		}
		if !same || code != 7 {
			t.Errorf("%s: same PID %v, exit %d; want the wrapper's PID and Fresh's exit", side, same, code)
		}
	}
}

func TestTheWrapperPassesNoConfigWhereThereIsNone(t *testing.T) {
	t.Parallel()
	for side, w := range wrappers(t) {
		if out, _, _ := run(t, w, false); out != "editor a b c\n" {
			t.Errorf("%s: out %q", side, out)
		}
	}
}

// The two sides' wrappers differ in the program they run alone: a guest's runs mise's Fresh at the
// role's pin, and the Mac's root's copy.
func TestTheWrappersDifferInTheirProgramAlone(t *testing.T) {
	t.Parallel()
	w := wrappers(t)
	if got := execLine.FindSubmatch(w["guest"]); got == nil || string(got[1]) != "/root/.local/share/mise/installs/github-sinelaw-fresh/VERSION/fresh" {
		t.Errorf("the guest's wrapper runs %q, want mise's Fresh at its pin", got)
	}
	if got := execLine.FindSubmatch(w["mac"]); got == nil || string(got[1]) != "/usr/local/bin/fresh-editor" {
		t.Errorf("the Mac's wrapper runs %q, want /usr/local/bin/fresh-editor", got)
	}
	guest, mac := execLine.ReplaceAll(w["guest"], nil), execLine.ReplaceAll(w["mac"], nil)
	if !bytes.Equal(guest, mac) {
		t.Errorf("the wrappers differ beyond their exec line:\n%s\n%s", guest, mac)
	}
}
