package guest

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/internal/e2e"
)

// superlogical is the apt repository of Superlogical's rex, which ws pins.
const superlogical = "https://pkgs.superlogical.com/rex/apt"

// rex checks the installed rex, its skill and hook in claude, and root's Rex config.
func rex(t *testing.T) {
	t.Helper()
	// Ubuntu's archive holds another rex of a higher version (ubuntu/roles/rex/README.md#the-pin).
	e2e.Check(t, "the installed rex comes from Superlogical's repository", rexOrigin)
	e2e.Check(t, "rex runs", ran("rex", "version"))
	// Rex's skill and hook are claude's after the setup (ubuntu/roles/rex/README.md#the-skill). The
	// host's plan ran the skill's check.
	e2e.Check(t, "rex skill status names claude's skill and hook current", rexSkillCurrent)
	e2e.Check(t, "Rex's hook prints nothing outside a pane", rexHookQuiet)
	// The host's plan ran the config's check.
	e2e.Check(t, "root's Rex config loads ws's module and lists its action", rexConfig)
}

// rexOrigin holds where apt-cache policy lists Superlogical's repository under the installed
// version.
func rexOrigin(ctx context.Context) error {
	policy, err := text(ctx, "apt-cache", "policy", "rex")
	if err != nil {
		return err
	}
	if !installedFrom(policy, superlogical) {
		return fmt.Errorf("apt-cache policy rex lists no %s under the installed version:\n%s", superlogical, policy)
	}
	return nil
}

// installedFrom holds where apt-cache policy's text lists the source under the installed version,
// which it marks by ***. The next version's line, at five blanks, ends that version's sources.
func installedFrom(policy, source string) bool {
	mine := false
	for line := range strings.Lines(policy) {
		line = strings.TrimSuffix(line, "\n")
		switch {
		case strings.HasPrefix(line, " *** "):
			mine = true
		case len(line) > 5 && strings.HasPrefix(line, "     ") && line[5] != ' ':
			mine = false
		default:
			if fields := strings.Fields(line); mine && len(fields) > 1 && fields[1] == source {
				return true
			}
		}
	}
	return false
}

// rexSkillCurrent holds where rex skill status names claude's two items, its skill and its hook,
// current.
func rexSkillCurrent(ctx context.Context) error {
	out, err := text(ctx, "rex", "skill", "status", "--json")
	if err != nil {
		return err
	}
	var status struct {
		Harnesses []struct {
			ID    string `json:"id"`
			Items []struct {
				State string `json:"state"`
			} `json:"items"`
		} `json:"harnesses"`
	}
	if err := json.Unmarshal([]byte(out), &status); err != nil {
		return fmt.Errorf("rex skill status --json: %w", err)
	}
	var states []string
	for _, h := range status.Harnesses {
		if h.ID == "claude" {
			for _, item := range h.Items {
				states = append(states, item.State)
			}
		}
	}
	if want := []string{"current", "current"}; !slices.Equal(states, want) {
		return fmt.Errorf("claude's states: got %q, want %q", states, want)
	}
	return nil
}

// rexHookQuiet holds where the hook's command exits 0 and prints nothing with no REX_BLOCK, outside
// a pane, as in a fork. It runs bare, as its wrapper's || true would hide a failure.
func rexHookQuiet(ctx context.Context) error {
	r := e2e.Cmd{Args: []string{"env", "-u", "REX_BLOCK", "rex", "__internal", "session-start", "--agent", "claude"},
		Stdin: strings.NewReader(`{"hook_event_name":"SessionStart"}` + "\n"), Show: io.Discard}.Run(ctx)
	if err := r.Exits(0); err != nil {
		return err
	}
	return e2e.Equal(r.Text(), "")
}

// forkedClaude matches a line that names ws's action as a word, as grep -w does.
var forkedClaude = regexp.MustCompile(`(?m)(^|[^[:alnum:]_])ws_forked_claude([^[:alnum:]_]|$)`)

// rexConfig holds where root's init.lua loads ws's module, and the server lists its action
// (ubuntu/roles/rex/README.md#forked-sessions). main's server read both files at its start, so it
// lists the action whether the config's reload works or not.
func rexConfig(ctx context.Context) error {
	if err := e2e.Run(ctx, "rex", "config", "check").Exits(0); err != nil {
		return err
	}
	actions, err := text(ctx, "rex", "actions")
	if err != nil {
		return err
	}
	if !forkedClaude.MatchString(actions) {
		return fmt.Errorf("rex actions lists no ws_forked_claude:\n%s", actions)
	}
	return nil
}
