package etcws_test

import (
	"testing"

	"github.com/zadykian/ws/internal/etcws"
)

func TestHolds(t *testing.T) {
	t.Parallel()
	for p, want := range map[string]bool{
		"/etc/ws/x": true, "/etc/ws/servers/a/values.yml": true,
		"/etc/ws/../x": false, "/etc/wsx": false, "/etc/ws": false, "/h/x": false,
	} {
		if got := etcws.Holds(p); got != want {
			t.Errorf("Holds(%q) = %v, want %v", p, got, want)
		}
	}
}
