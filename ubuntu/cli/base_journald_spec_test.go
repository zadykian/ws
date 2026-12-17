package cli

import (
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/ubuntu/values"
)

const journaldDropIn = "/etc/systemd/journald.conf.d/syslog.conf"

// sideUnits loads the specs of the side on m and u, with an empty values file.
func sideUnits(t *testing.T, m effect.Machine, u *effecttest.Units, side string) []kind.Unit {
	var v any
	var err error
	if side == "host" {
		v, err = values.ParseHost(nil)
	} else {
		v, err = values.Parse(nil)
	}
	if err != nil {
		t.Fatal(err)
	}
	return loadSpecs(t, kind.Env{M: m, U: u, Out: &effecttest.Out{}, Data: v, Side: side, Self: selfPath})
}

// On each side, the drop-in that replaces Ubuntu's turns journald's forward to rsyslog off, a
// change restarts journald once, and a second run changes nothing.
func TestBaseJournaldForwardsNothingToSyslog(t *testing.T) {
	t.Parallel()
	for _, side := range []string{"guest", "host"} {
		m := effecttest.NewMachine()
		u := &effecttest.Units{States: map[string]effect.UnitState{"systemd-journald.service": {Active: true}}}
		applyUnit(t, sideUnits(t, m, u, side), "service/base-journald")
		if got := string(m.Files[journaldDropIn]); !strings.HasSuffix(got, "\n[Journal]\nForwardToSyslog=no\n") {
			t.Errorf("%s: %s holds\n%s", side, journaldDropIn, got)
		}
		if !strings.Contains(strings.Join(u.Calls, "\n"), "restart systemd-journald.service") {
			t.Errorf("%s: calls %q, want journald restarted", side, u.Calls)
		}
		if got := applyUnit(t, sideUnits(t, m, u, side), "service/base-journald"); got != nil {
			t.Errorf("%s: second plan = %q, want none", side, got)
		}
	}
}
