package client

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/e2e/probe"
	"github.com/zadykian/ws/internal/e2e"
)

// installing bounds claude's installer, which downloads claude.
const installing = 5 * time.Minute

// mark is the text of the first line of each file that ws writes for claude.
const mark = "Written by github.com/zadykian/ws"

// claude checks claude's held keys and choices, merged into ~/.claude/settings.json with no claude
// on the runner, and the rules that each session loads.
func (m *mac) claude(t *testing.T) {
	ctx := t.Context()
	cores := e2e.Run(ctx, "sysctl", "-n", "hw.ncpu")
	e2e.Error(t, cores.Exits(0))
	if err := probe.ClaudeSettings(".", m.home, "readonly", cores.Text()); err != nil {
		e2e.Error(t, fmt.Errorf("~/.claude/settings.json lacks a rule of readonly, a choice, the days or a cap at hw.ncpu: %w", err))
	}
	var settings struct {
		Permissions struct {
			Allow []any `json:"allow"`
			Deny  any   `json:"deny"`
		} `json:"permissions"`
	}
	if text, err := read(m.home + "/.claude/settings.json"); err != nil {
		e2e.Error(t, err)
	} else if err := json.Unmarshal([]byte(text), &settings); err != nil {
		e2e.Error(t, fmt.Errorf("~/.claude/settings.json: %w", err))
	} else if slices.Contains(settings.Permissions.Allow, any("Edit")) || settings.Permissions.Deny != nil {
		e2e.Error(t, errors.New("~/.claude/settings.json holds a rule of developer's: Edit or a deny"))
	}
	// The rules that each session loads (macos/roles/claude/README.md#the-rules). ws.md is mise's
	// link into the tree, and ws-mac.md is ws's file.
	rules := m.home + "/.claude/rules"
	info, err := os.Lstat(rules + "/ws.md")
	if err != nil || info.Mode()&os.ModeSymlink == 0 || !startsWithMark(rules+"/ws.md") || !startsWithMark(rules+"/ws-mac.md") {
		e2e.Error(t, errors.New("~/.claude/rules lacks ws.md as mise's link of ws's file, or ws-mac.md"))
	}
}

// startsWithMark holds where the file's first line holds ws's mark.
func startsWithMark(path string) bool {
	text, err := read(path)
	first, _, _ := strings.Cut(text, "\n")
	return err == nil && strings.Contains(first, mark)
}

// claudeToolkit checks the toolkit's plugins on the Mac (macos/roles/claude/README.md#stateclaude-plugins).
// The job drops the apps, so no cask brings claude, and the case installs it by its own installer.
// claude stays, so the later runs find the plugins in place.
func (m *mac) claudeToolkit(t *testing.T) {
	ctx := t.Context()
	bin := "/opt/homebrew/bin/claude"
	if exists(bin) {
		e2e.Fatal(t, fmt.Errorf("%s is on the runner before the case, as no cask of the apps runs here", bin))
	}
	script := e2e.Cmd{Args: []string{"curl", "-fsSL", "--retry", "3", "https://claude.ai/install.sh"}, Bound: installing}.Run(ctx)
	e2e.Fatal(t, script.Exits(0))
	install := e2e.Cmd{Args: []string{"bash"}, Stdin: strings.NewReader(script.Text() + "\n"), Bound: installing, Show: os.Stdout}
	e2e.Fatal(t, install.Run(ctx).Exits(0))
	e2e.Fatal(t, os.Symlink(m.home+"/.local/bin/claude", bin))
	if err := m.setup(ctx).Exits(0); err != nil {
		e2e.Fatal(t, fmt.Errorf("ws macos setup with claude in place failed: %w", err))
	}
	if err := probe.Toolkit(ctx, bin, m.home, "."); err != nil {
		e2e.Error(t, fmt.Errorf("claude lacks the toolkit's marketplace, or one of its plugins on at user scope: %w", err))
	}
	// The plan below runs the unit's check too, but lets it print: this asks for no output.
	if err := joined(ctx, ws, "macos", "claude", "plugins", "--check").Empty(); err != nil {
		e2e.Error(t, fmt.Errorf("ws macos claude plugins --check is not quiet after a setup: %w", err))
	}
	if err := m.plan(ctx).Exits(0); err != nil {
		e2e.Error(t, fmt.Errorf("the plan after the toolkit's setup: %w", err))
	}
}
