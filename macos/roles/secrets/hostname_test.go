package secrets_test

import (
	"strings"
	"testing"

	"github.com/zadykian/ws/macos/roles/secrets"
)

func TestCheckHostname(t *testing.T) {
	t.Parallel()
	for _, h := range []string{"ws", "ws-a1", "1", strings.Repeat("a", 63)} {
		if err := secrets.CheckHostname(h); err != nil {
			t.Errorf("CheckHostname(%q) gives %v", h, err)
		}
	}
	for _, h := range []string{"nano", "backup", "fleet", "local", "default", "Ws", "ws.lan", "-ws", "ws-", "ws_a", "", strings.Repeat("a", 64)} {
		if err := secrets.CheckHostname(h); err == nil || !strings.Contains(err.Error(), "set a hostname of one label at ws") {
			t.Errorf("CheckHostname(%q) gives %v, want the hint", h, err)
		}
	}
}
