package values

import (
	"testing"
)

func TestClaudeTakesNoNotificationsChannel(t *testing.T) {
	t.Parallel()
	if _, err := Parse([]byte("WS_CLAUDE_NOTIFICATIONS: auto\n")); err == nil {
		t.Error("WS_CLAUDE_NOTIFICATIONS is taken")
	}
}
