//go:build linux

package units

import (
	"context"
	"strings"
	"testing"

	"github.com/coreos/go-systemd/v22/dbus"

	"github.com/zadykian/ws/engine/core/effect"
)

func TestUnitState(t *testing.T) {
	t.Parallel()
	unit := func(active string) []dbus.UnitStatus {
		return []dbus.UnitStatus{{Name: "a.service", ActiveState: active}}
	}
	for _, tt := range []struct {
		file  string
		units []dbus.UnitStatus
		want  effect.UnitState
	}{
		{"", nil, effect.UnitState{}},
		{"enabled", unit("active"), effect.UnitState{Enabled: true, Active: true}},
		{"static", unit("inactive"), effect.UnitState{Enabled: true}},
		{"disabled", unit("failed"), effect.UnitState{Failed: true}},
		{"masked", unit("activating"), effect.UnitState{}},
		{"enabled", unit("reloading"), effect.UnitState{Enabled: true, Active: true}},
		{"enabled", unit("refreshing"), effect.UnitState{Enabled: true, Active: true}},
	} {
		if got := unitState(tt.file, tt.units, "a.service"); got != tt.want {
			t.Errorf("unitState(%q, %v) = %+v, want %+v", tt.file, tt.units, got, tt.want)
		}
	}
}

var _ effect.Units = OSUnits{}

func TestOSUnitsRefuseABareName(t *testing.T) {
	t.Parallel()
	ctx, u := context.Background(), OSUnits{}
	_, state := u.State(ctx, "docker")
	if state == nil || !strings.Contains(state.Error(), "suffix") {
		t.Errorf("State on a bare name: %v", state)
	}
	for call, err := range map[string]error{
		"enable":       u.Enable(ctx, "docker.service", "docker"),
		"disable":      u.Disable(ctx, "docker"),
		"start":        u.Start(ctx, "docker"),
		"restart":      u.Restart(ctx, "docker"),
		"reload":       u.Reload(ctx, "docker"),
		"stop":         u.Stop(ctx, "docker"),
		"reset-failed": u.ResetFailed(ctx, "docker"),
	} {
		if err == nil || !strings.Contains(err.Error(), "suffix") {
			t.Errorf("%s on a bare name: %v", call, err)
		}
	}
}

// instances is systemd's answer for an instance of a template, whose UnitFileState reads the link
// that enabled it while its unit file list names the template alone.
type instances struct{ enabled map[string]bool }

func (i instances) fileState(_ context.Context, name string) (string, error) {
	if i.enabled[name] {
		return "enabled", nil
	}
	return "disabled", nil
}

func (instances) units(context.Context, string) ([]dbus.UnitStatus, error) { return nil, nil }

func (instances) needsReload(context.Context, string) (bool, error) { return false, nil }

func TestReadStateEnabledInstance(t *testing.T) {
	t.Parallel()
	m := instances{enabled: map[string]bool{"ws-ssh-agent@g.socket": true}}
	for name, want := range map[string]bool{"ws-ssh-agent@g.socket": true, "ws-ssh-agent@h.socket": false} {
		got, err := readState(context.Background(), m, name)
		if err != nil || got.Enabled != want {
			t.Errorf("readState(%s) = %+v, %v; want Enabled %v", name, got, err, want)
		}
	}
}
