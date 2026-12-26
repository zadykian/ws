package cli

import (
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
)

// base's units that raise the host's TCP timers, so that a sleeping Mac's ssh session lives on.

const (
	tcpFile = "/etc/sysctl.d/99-tcp.conf"
	// tcpInForce and tcpLoads are the commands of service/base-tcp's drift.
	tcpInForce = "cat /proc/sys/net/ipv4/tcp_keepalive_time /proc/sys/net/ipv4/tcp_retries2"
	tcpLoads   = `awk -F  *= * $1 == "net.ipv4.tcp_keepalive_time" || $1 == "net.ipv4.tcp_retries2" { print $2 } ` + tcpFile
)

// The file holds the keys in the order that the drift's cat reads them, or each run restarts.
func TestBaseTCPFileRaisesBothTimers(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	units, _ := baseUnits(t, "host", m, &effecttest.Units{})
	applyUnit(t, units, "file/base-tcp")
	got := string(m.Files[tcpFile])
	const keys = "\nnet.ipv4.tcp_keepalive_time = 86400\nnet.ipv4.tcp_retries2 = 255\n"
	if !strings.HasPrefix(got, "# Written by github.com/zadykian/ws") || !strings.HasSuffix(got, keys) || m.Modes[tcpFile] != 0o644 {
		t.Errorf("the file:\n%s\nmode %o; want the header, then%sat 644", got, m.Modes[tcpFile], keys)
	}
}

func TestBaseTCPRestartsOnDrift(t *testing.T) {
	t.Parallel()
	for now, restart := range map[string]bool{"7200\n15\n": true, "86400\n15\n": true, "7200\n255\n": true, "86400\n255\n": false} {
		m, u := effecttest.NewMachine(), &effecttest.Units{States: map[string]effect.UnitState{
			"systemd-sysctl.service": {Active: true},
		}}
		m.Results[tcpInForce] = effecttest.Result{Out: []byte(now)}
		m.Results[tcpLoads] = effecttest.Result{Out: []byte("86400\n255\n")}
		units, _ := baseUnits(t, "host", m, u)
		applyUnit(t, units, "file/base-tcp")
		applyUnit(t, units, "service/base-tcp")
		if want := map[bool][]string{true: {"restart systemd-sysctl.service"}}[restart]; !slices.Equal(u.Calls, want) {
			t.Errorf("in force %q: calls %q, want %q", now, u.Calls, want)
		}
	}
}

// A guest's session rides the host's socket, so a guest keeps the kernel's defaults.
func TestBaseTCPOnAHostAlone(t *testing.T) {
	t.Parallel()
	for side, want := range map[string]bool{"host": true, "guest": false} {
		units, _ := baseUnits(t, side, effecttest.NewMachine(), &effecttest.Units{})
		for _, name := range []string{"file/base-tcp", "service/base-tcp"} {
			if got := slices.Contains(kind.Names(units), name); got != want {
				t.Errorf("a %s loads %s: %v, want %v", side, name, got, want)
			}
		}
	}
}
