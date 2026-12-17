package values

import (
	"strings"
	"testing"
)

func TestNotifyTakesTelegramsAPIByDefault(t *testing.T) {
	t.Parallel()
	if got := DefaultHost().Notify.API; got != "https://api.telegram.org" {
		t.Errorf("WS_NOTIFY_API = %q, want Telegram's", got)
	}
}

// The token rides in the API's path, so the base takes https, or http on loopback alone, and no
// part that would move or extend the path.
func TestNotifyCheckTakesABaseAlone(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		api string
		ok  bool
	}{
		{"https://api.telegram.org", true},
		{"https://api.telegram.org:443", true},
		{"https://api.telegram.org/", true},
		{"http://127.0.0.1:18080", true},
		{"http://[::1]:8080", true},
		{"http://localhost:8080", true},
		{"http://example.com", false},
		{"http://127.0.0.2:8080", false},
		{"https://x/bot", false},
		{"https://x?q", false},
		{"https://x?", false},
		{"https://x#f", false},
		{"https://u@x", false},
		{"https://x:0", false},
		{"https://x:65536", false},
		{"https://", false},
		{"ftp://x", false},
		{"x", false},
		{"https:x", false},
		{"https://x\n", false},
		{"", false},
	} {
		err := Notify{API: tc.api}.check()
		if (err == nil) != tc.ok {
			t.Errorf("%q: check = %v, want ok %v", tc.api, err, tc.ok)
		}
		if err != nil && !strings.Contains(err.Error(), "WS_NOTIFY_API") {
			t.Errorf("%q: %v names no key", tc.api, err)
		}
	}
}

func TestParseHostTakesTheNotifyKey(t *testing.T) {
	t.Parallel()
	h, err := ParseHost([]byte("WS_NOTIFY_API: http://127.0.0.1:18080\n"))
	if err != nil || h.Notify.API != "http://127.0.0.1:18080" {
		t.Errorf("ParseHost = %+v, %v, want the fake's base", h.Notify, err)
	}
	if _, err := ParseHost([]byte("WS_NOTIFY_API: http://api.telegram.org\n")); err == nil || !strings.Contains(err.Error(), "WS_NOTIFY_API") {
		t.Errorf("ParseHost of http elsewhere = %v, want WS_NOTIFY_API refused", err)
	}
}
