package values

import "testing"

func TestServersDir(t *testing.T) {
	t.Parallel()
	for dir, want := range map[string]string{"": "/etc/ws/servers", "/x/ws": "/x/ws", "ws": "/w/ws"} {
		if got := ServersDir(func(k string) string { return map[string]string{"HOME": "/h", "WS_SERVERS": dir}[k] }, "/w"); got != want {
			t.Errorf("WS_SERVERS=%q: ServersDir = %q, want %q", dir, got, want)
		}
	}
}
