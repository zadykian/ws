package cli

import (
	"strings"
	"testing"

	"github.com/zadykian/ws/macos/values"
)

func TestRemoveRefusesAWrongName(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct{ arg, want string }{
		"unknown name": {"nope", "no server named nope in /etc/ws/servers, which holds lab and srv"},
		"bad name":     {"Bad_Name", "Bad_Name is not a server's name: " + values.NameForm},
		"path":         {"../srv", "../srv is not a server's name: " + values.NameForm},
	} {
		t.Run(name, func(t *testing.T) {
			p, m := removeFixture()
			status, _, stderr := runWs(p, "macos", "servers", "remove", tc.arg)
			if status != 1 || !strings.Contains(stderr, tc.want) {
				t.Errorf("status = %d, stderr = %q; want 1 and %q", status, stderr, tc.want)
			}
			for _, call := range m.Calls {
				if strings.Contains(call, "rm -rf ") {
					t.Errorf("a refused remove ran %q", call)
				}
			}
		})
	}
}
