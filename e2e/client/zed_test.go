package client

import (
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/zadykian/ws/internal/e2e"
)

// version matches the line that zed --version prints for the cask's app.
var version = regexp.MustCompile(`(?m)^Zed [0-9.]+ – /Applications/Zed\.app$`)

// zed checks Zed's app and files. mise bootstrap writes Zed's seed settings.json only where none
// was, and leaves it after, with no change in its plan.
func (m *mac) zed(t *testing.T) {
	ctx := t.Context()
	dir := m.home + "/.config/zed"
	if !isDir("/Applications/Zed.app") {
		e2e.Error(t, errors.New("mise bootstrap installed no /Applications/Zed.app"))
	}
	e2e.Error(t, m.cask(ctx, "zed"))
	global := dir + "/global_settings.json"
	if err := firstLine(global, "// Written by github.com/zadykian/ws, whose next run replaces any change made here."); err != nil {
		e2e.Error(t, fmt.Errorf("global_settings.json has no ws header: %w", err))
	}
	e2e.Error(t, same(global, "macos/roles/zed/files/global_settings.json"))
	settings := dir + "/settings.json"
	if err := firstLine(settings, "// Zed's own settings, which its UI writes. ws wrote this once, where none was; ws's"); err != nil {
		e2e.Error(t, fmt.Errorf("settings.json has no seed comment: %w", err))
	}
	if err := hasLine(settings, `{ "ssh_connections": [{ "host": "srv" }] }`); err != nil {
		e2e.Error(t, fmt.Errorf("settings.json has no seed for the host srv: %w", err))
	}
	e2e.Error(t, hasLine("/etc/paths.d/ws", "/opt/homebrew/bin"))
	r := e2e.Run(ctx, "zsh", "-lc", "command -v zed")
	if err := r.Exits(0); err != nil {
		e2e.Error(t, err)
	} else if !lineIn(r.Stdout, "/opt/homebrew/bin/zed") {
		e2e.Error(t, fmt.Errorf("a login shell's zed is not the cask's: %s", r.Text()))
	}
	// A login shell with none of the job's PATH, as a new terminal's.
	v := shown(ctx, "env", "-i", "HOME="+m.home, "zsh", "-lc", "zed --version")
	if err := v.Ended(); err != nil {
		e2e.Error(t, err)
	} else if !version.MatchString(v.Stdout) {
		e2e.Error(t, fmt.Errorf("zed --version in a login shell is not Zed N – /Applications/Zed.app: %s", v.Text()))
	}

	e2e.Fatal(t, os.WriteFile(settings, []byte("{ \"theme\": \"mine\" }\n"), 0o600))
	if err := m.setup(ctx).Exits(0); err != nil {
		e2e.Fatal(t, fmt.Errorf("mise bootstrap failed: %w", err))
	}
	if err := holds(settings, `{ "theme": "mine" }`); err != nil {
		e2e.Error(t, fmt.Errorf("mise bootstrap changed a settings.json that was there: %w", err))
	}
	if err := m.plan(ctx).Exits(0); err != nil {
		e2e.Error(t, fmt.Errorf("the plan with the user's settings.json: %w", err))
	}
}

// zedKeymap writes a keymap.json without ws's mark at its top, which is left, and its unit's read
// warns. mise runs that read for its plan and shows none of its warnings, so ws unit read shows it
// here. The next bootstrap must write ws's back: a foreign keymap.json left behind would make every
// later read warn.
func (m *mac) zedKeymap(t *testing.T) {
	ctx := t.Context()
	file := m.home + "/.config/zed/keymap.json"
	role := "macos/roles/zed/files/keymap.json"
	e2e.Error(t, same(file, role))
	e2e.Fatal(t, os.WriteFile(file, []byte("[]\n"), 0o600))
	if err := m.setup(ctx).Exits(0); err != nil {
		e2e.Fatal(t, fmt.Errorf("mise bootstrap failed: %w", err))
	}
	if err := holds(file, "[]"); err != nil {
		e2e.Error(t, fmt.Errorf("mise bootstrap changed a keymap.json that is not ws's: %w", err))
	}
	r := e2e.Cmd{Args: []string{ws, "unit", "read", "file/zed-keymap"}, Dir: "/opt/ws", Show: io.Discard}.Run(ctx)
	if err := r.Ended(); err != nil {
		e2e.Error(t, err)
	} else if !strings.Contains(r.Stdout, "keymap.json lacks the line") {
		e2e.Error(t, fmt.Errorf("ws unit read did not warn of the foreign keymap.json:\n%s", r.Stdout))
	}
	e2e.Fatal(t, os.Remove(file))
	if err := m.setup(ctx).Exits(0); err != nil {
		e2e.Fatal(t, fmt.Errorf("mise bootstrap failed after the file went: %w", err))
	}
	if err := same(file, role); err != nil {
		e2e.Error(t, fmt.Errorf("mise bootstrap did not write ws's keymap.json back: %w", err))
	}
	if err := m.plan(ctx).Exits(0); err != nil {
		e2e.Error(t, fmt.Errorf("the plan after ws's keymap.json came back: %w", err))
	}
}

// hasLine holds where a line of the file is want, as grep -qxF does.
func hasLine(path, want string) error {
	text, err := read(path)
	if err != nil {
		return err
	}
	if !lineIn(text, want) {
		return fmt.Errorf("%s has no line %q", path, want)
	}
	return nil
}

// lineIn holds where a line of text is want.
func lineIn(text, want string) bool {
	for line := range strings.Lines(text) {
		if strings.TrimSuffix(line, "\n") == want {
			return true
		}
	}
	return false
}

// holds holds where the file's text, less its trailing newlines, is want, as $(cat FILE) reads it.
func holds(path, want string) error {
	text, err := read(path)
	if err != nil {
		return err
	}
	return e2e.Equal(strings.TrimRight(text, "\n"), want)
}
