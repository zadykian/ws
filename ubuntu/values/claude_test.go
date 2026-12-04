package values

import (
	"strings"
	"testing"
)

// The claude role holds a file for each set it takes, and no other.
func TestClaudeRefusesASetTheRoleLacks(t *testing.T) {
	for set, ok := range map[string]bool{"read-only": true, "developer": true, "none": true, "wide": false, "": false} {
		_, err := Parse([]byte("WS_CLAUDE_PERMISSIONS: '" + set + "'\n"))
		if ok != (err == nil) || !ok && !strings.Contains(err.Error(), "WS_CLAUDE_PERMISSIONS is \""+set+"\": it takes read-only, developer or none") {
			t.Errorf("WS_CLAUDE_PERMISSIONS %q: Parse = %v, want taken %v", set, err, ok)
		}
	}
}

func TestClaudeTakesNoNotificationsChannel(t *testing.T) {
	if _, err := Parse([]byte("WS_CLAUDE_NOTIFICATIONS: auto\n")); err == nil {
		t.Error("WS_CLAUDE_NOTIFICATIONS is taken")
	}
}
