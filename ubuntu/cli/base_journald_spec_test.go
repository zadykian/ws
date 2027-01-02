package cli

import (
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
)

const journaldDropIn = "/etc/systemd/journald.conf.d/syslog.conf"

// On each side, the drop-in that replaces Ubuntu's turns journald's forward to rsyslog off, a
// change restarts journald once, and a second run changes nothing.
func TestBaseJournaldForwardsNothingToSyslog(t *testing.T) {
	t.Parallel()
	for side, v := range sideValues() {
		m := effecttest.NewMachine()
		u := &effecttest.Units{States: map[string]effect.UnitState{"systemd-journald.service": {Active: true}}}
		applyUnit(t, loadSide(t, side, kind.Env{M: m, U: u}, v), "service/base-journald")
		if got := string(m.Files[journaldDropIn]); !strings.HasSuffix(got, "\n[Journal]\nForwardToSyslog=no\n") {
			t.Errorf("%s: %s holds\n%s", side, journaldDropIn, got)
		}
		if !strings.Contains(strings.Join(u.Calls, "\n"), "restart systemd-journald.service") {
			t.Errorf("%s: calls %q, want journald restarted", side, u.Calls)
		}
		if got := applyUnit(t, loadSide(t, side, kind.Env{M: m, U: u}, v), "service/base-journald"); got != nil {
			t.Errorf("%s: second plan = %q, want none", side, got)
		}
	}
}
