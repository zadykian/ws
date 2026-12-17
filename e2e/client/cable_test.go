package client

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/zadykian/ws/internal/e2e"
)

// networksetup is the stand-in that goes first on PATH, with services whose names no Mac has, so
// that a call of the runner's own changes nothing. It logs each -setmanual with its count of
// arguments, takes it from root alone, and keeps in files each service's settings and any line its
// getinfo writes to stderr.
const networksetup = `#!/bin/sh
state=${0%/bin/*}
info=$state/info-$(printf '%s' "${2-}" | tr -c 'A-Za-z0-9' _)
[ "$1" != -setmanual ] || echo "$# $*" >>"$state/setmanual.log"
[ "$1" != -setmanual ] || [ "$(id -u)" = 0 ] || exit 1
case $1:${2-} in
-listallnetworkservices:)
    printf '%s\n' 'An asterisk (*) denotes that a network service is disabled.' \
        'ws stand-in 10/100/1G/2.5G LAN' '*ws stand-in bridge' 'ws stand-in no-op' \
        'ws stand-in failing'
    ;;
-getinfo:'ws stand-in '*)
    [ ! -f "$info.err" ] || cat "$info.err" >&2
    [ -f "$info" ] || printf '%s\n' 'DHCP Configuration' 'IP address: 198.51.100.20' \
        'Subnet mask: 255.255.255.0' 'Router: (null)' >"$info"
    cat "$info"
    ! grep -q . "$info" || printf '%s\n' 'IPv6: Automatic' 'IPv6 Router: none'
    ;;
-setmanual:'ws stand-in no-op') ;;
-setmanual:'ws stand-in failing') exit 1 ;;
-setmanual:'ws stand-in 10/100/1G/2.5G LAN' | -setmanual:'ws stand-in bridge')
    printf '%s\n' 'Manual Configuration' "IP address: $3" "Subnet mask: $4" \
        "Router: ${5:-(null)}" >"$info"
    ;;
*) echo "${2-} is not a recognized network service." && exit 4 ;;
esac
`

// cableArgs are the address and mask that ws macos cable gives the cable's service.
const cableArgs = "10.77.0.2 255.255.255.252"

// cable checks ws macos cable on the job's server file, which it puts back as it ends. Its
// networksetup is the stand-in, and its sudo the runner's.
type cable struct {
	t *testing.T
	// tmp holds the stand-in in bin, its log and its services' settings.
	tmp string
	// job is the job's server file as the case found it.
	job string
}

// cableKeys checks values.yml's cable keys, by ws macos cable.
func (m *mac) cableKeys(t *testing.T) {
	ctx := t.Context()
	c := &cable{t: t, tmp: t.TempDir()}
	job, err := confPrint("/etc/ws", "ws")
	e2e.Fatal(t, err)
	c.job = job
	e2e.Cleanup(t, e2e.Bound, func(ctx context.Context) {
		_ = confWrite(ctx, "/etc/ws", "ws", job)
	})
	e2e.Fatal(t, os.Mkdir(c.tmp+"/bin", 0o700))
	e2e.Fatal(t, os.WriteFile(c.tmp+"/setmanual.log", nil, 0o600))
	e2e.Fatal(t, os.WriteFile(c.tmp+"/bin/networksetup", []byte(networksetup), 0o755)) //nolint:gosec // root runs it
	t.Setenv("PATH", c.tmp+"/bin:"+os.Getenv("PATH"))

	// A run must run one networksetup -setmanual through sudo, and print it.
	if path, err := exec.LookPath("networksetup"); err != nil || path != c.tmp+"/bin/networksetup" {
		e2e.Fatal(t, errors.Join(fmt.Errorf("networksetup is %q, not the stand-in, so the cable's cases go", path), err))
	}
	service := "ws stand-in 10/100/1G/2.5G LAN"
	c.with(ctx, "WS_CABLE_SERVICE: "+service)
	c.prints(ctx, `ws macos cable: run networksetup -setmanual "`+service+`" `+cableArgs)
	c.logged("4 -setmanual " + service + " " + cableArgs)
	// A disabled service draws a warning on every run, and still gets the settings.
	c.with(ctx, "WS_CABLE_SERVICE: ws stand-in bridge")
	warning := `ws macos cable: warning: networksetup lists "ws stand-in bridge", WS_CABLE_SERVICE in` +
		` the server's values.yml, as disabled, so the cable carries nothing: turn it on in` +
		` System Settings › Network`
	c.prints(ctx, warning+"\n"+`ws macos cable: run networksetup -setmanual "ws stand-in bridge" `+cableArgs)
	c.prints(ctx, warning)
	c.logged("4 -setmanual ws stand-in bridge " + cableArgs)
	// A service the list lacks stops ws macos cable, though its name begins or ends one listed, or
	// is a glob that matches one.
	for _, service := range []string{"ws stand-in absent", "ws stand-in", "stand-in 10/100/1G/2.5G LAN", "ws stand-in*"} {
		c.with(ctx, "WS_CABLE_SERVICE: "+service)
		c.stops(ctx, `ws macos cable: networksetup -listallnetworkservices lacks "`+service+
			`", WS_CABLE_SERVICE in the server's values.yml`)
	}
	c.logged()
	// A -setmanual that fails stops ws macos cable.
	c.with(ctx, "WS_CABLE_SERVICE: ws stand-in failing")
	c.stops(ctx, `ws macos cable: networksetup -setmanual "ws stand-in failing" `+cableArgs+" failed: ")
	// The failed call's line goes from the log, as the next check counts its own calls alone.
	e2e.Fatal(t, os.WriteFile(c.tmp+"/setmanual.log", nil, 0o600))
	// The no-op's -setmanual exits 0 and changes nothing, which only the check after it catches. So
	// ws macos cable must stop on each setting that differs, and name it. The cable's address alone,
	// with no mask or router line, must pass.
	c.with(ctx, "WS_CABLE_SERVICE: ws stand-in no-op")
	c.differs(ctx, "DHCP Configuration", "DHCP Configuration", "IP address: 10.77.0.2")
	c.differs(ctx, "Manually Using DHCP Router Configuration", "Manually Using DHCP Router Configuration",
		"IP address: 10.77.0.2")
	c.differs(ctx, "IP address: 192.0.2.2", "Manual Configuration", "IP address: 192.0.2.2")
	c.differs(ctx, "IP address: 10.77.0.2/30", "Manual Configuration", "IP address: 10.77.0.2/30")
	c.differs(ctx, "Subnet mask: 255.255.255.0", "Manual Configuration", "IP address: 10.77.0.2",
		"Subnet mask: 255.255.255.0")
	c.differs(ctx, "Router: 10.77.0.1", "Manual Configuration", "IP address: 10.77.0.2", "Router: 10.77.0.1")
	c.differs(ctx, "nothing")
	c.info("Manual Configuration", "IP address: 10.77.0.2")
	c.prints(ctx, "")
	// So must a Manual Configuration with no address line, as getinfo may show while undocked.
	c.info("Manual Configuration")
	c.prints(ctx, "")
	c.logged()
	// What getinfo writes to stderr reaches the terminal, and counts as none of its settings.
	e2e.Fatal(t, os.WriteFile(c.tmp+"/info-ws_stand_in_no_op.err", []byte("networksetup: a diagnostic\n"), 0o600))
	c.prints(ctx, "networksetup: a diagnostic")
	e2e.Fatal(t, os.Remove(c.tmp+"/info-ws_stand_in_no_op.err"))
	c.logged()
}

// with gives the job's server file those lines in place of the job's of the same keys, as the
// strict reader takes a key once.
func (c *cable) with(ctx context.Context, lines ...string) {
	c.t.Helper()
	e2e.Fatal(c.t, confWrite(ctx, "/etc/ws", "ws", c.job))
	e2e.Fatal(c.t, confSet(ctx, "/etc/ws", "ws", lines...))
}

// run runs ws macos cable, its stderr joined to its stdout.
func (c *cable) run(ctx context.Context) e2e.Result {
	return joined(ctx, ws, "macos", "cable")
}

// prints runs ws macos cable, which must print text alone.
func (c *cable) prints(ctx context.Context, text string) {
	c.t.Helper()
	r := c.run(ctx)
	if err := r.Exits(0); err != nil {
		e2e.Error(c.t, fmt.Errorf("ws macos cable failed: %w", err))
	}
	if err := e2e.Equal(r.Text(), text); err != nil {
		e2e.Error(c.t, fmt.Errorf("ws macos cable printed: %w", err))
	}
}

// stops runs ws macos cable, which must stop with one line that starts with text.
func (c *cable) stops(ctx context.Context, text string) {
	c.t.Helper()
	r := c.run(ctx)
	e2e.Error(c.t, ended(r))
	if r.Code == 0 {
		e2e.Error(c.t, fmt.Errorf("ws macos cable went on where it should stop: %s", r.Text()))
	}
	switch out := r.Text(); {
	case strings.Contains(out, "\n"):
		e2e.Error(c.t, fmt.Errorf("ws macos cable printed more than one line: %s", out))
	case !strings.HasPrefix(out, text):
		e2e.Error(c.t, fmt.Errorf("ws macos cable stopped on %q, not %q", out, text))
	}
}

// logged checks that the stand-in logged the lines since the last check. Where it logged other
// calls, ws macos cable may reach another networksetup, so the test stops there.
func (c *cable) logged(lines ...string) {
	c.t.Helper()
	got, err := read(c.tmp + "/setmanual.log")
	e2e.Fatal(c.t, err)
	e2e.Fatal(c.t, os.WriteFile(c.tmp+"/setmanual.log", nil, 0o600))
	if err := e2e.Equal(strings.TrimRight(got, "\n"), strings.Join(lines, "\n")); err != nil {
		e2e.Fatal(c.t, fmt.Errorf("the stand-in's log, so the cable's other cases go: %w", err))
	}
}

// info gives the no-op service the settings lines, as getinfo shows them.
func (c *cable) info(lines ...string) {
	c.t.Helper()
	text := strings.Join(lines, "\n") + "\n"
	e2e.Fatal(c.t, os.WriteFile(c.tmp+"/info-ws_stand_in_no_op", []byte(text), 0o600))
}

// differs gives the no-op service the settings lines, on which ws macos cable must run one
// -setmanual and stop, naming what.
func (c *cable) differs(ctx context.Context, what string, lines ...string) {
	c.t.Helper()
	line := `networksetup -setmanual "ws stand-in no-op" ` + cableArgs
	c.info(lines...)
	c.stops(ctx, `ws macos cable: networksetup -getinfo "ws stand-in no-op" shows `+what+" after "+line+": ")
	c.logged("4 -setmanual ws stand-in no-op " + cableArgs)
}
