package cli

import (
	"testing"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/ubuntu/values"
)

// The switch off disables and stops the timer that an earlier run started, on each side. Its files
// stay, so that a run by hand still upgrades.
func TestBaseTurnsTheNightsTimerOffByItsValue(t *testing.T) {
	t.Parallel()
	const off = "WS_NIGHTLY_UPGRADES_ENABLED: false\n"
	guest, err := values.Parse([]byte(off))
	if err != nil {
		t.Fatal(err)
	}
	host, err := values.ParseHost([]byte(off))
	if err != nil {
		t.Fatal(err)
	}
	for side, data := range map[string]any{"host": host, "guest": guest} {
		m, u := effecttest.NewMachine(), &effecttest.Units{}
		u.States = map[string]effect.UnitState{"ws-upgrade.timer": {Enabled: true, Active: true}}
		units := loadSpecs(t, kind.Env{M: m, U: u, Out: &effecttest.Out{}, Data: data, Side: side, Self: selfPath})
		applyUnit(t, units, "service/base-upgrade")
		if s := u.States["ws-upgrade.timer"]; s.Enabled || s.Active {
			t.Errorf("the %s's timer is %+v, want it disabled and stopped", side, s)
		}
		for _, file := range []string{"/etc/systemd/system/ws-upgrade.service", "/etc/systemd/system/ws-upgrade.timer"} {
			if _, ok := m.Files[file]; !ok {
				t.Errorf("the %s holds no %s, want it for a run by hand", side, file)
			}
		}
		if got := applyUnit(t, units, "service/base-upgrade"); got != nil {
			t.Errorf("the %s's second plan: %q, want none", side, got)
		}
	}
}
