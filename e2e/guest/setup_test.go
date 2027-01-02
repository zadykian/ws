package guest

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/zadykian/ws/internal/e2e"
)

// prepare checks that apt's daily services never ran, and installs netcat for the port cases' web
// servers. It makes the lab, a second network in a namespace of its own, as main has no other. The
// port cases publish ports and reach them from there.
func prepare(t *testing.T) {
	t.Helper()
	ctx := t.Context()
	t.Setenv("HOME", "/root")
	t.Setenv("DEBIAN_FRONTEND", "noninteractive")
	// main's timers hold no stamp at its first boot, so neither of apt's daily services has run. One
	// that ran under the bootstrap would hold dpkg's lock, which the host checks the first run's log
	// for.
	e2e.Check(t, "apt's daily services did not run", aptIdle)
	e2e.Fatal(t, e2e.Cmd{Args: []string{"apt-get", "install", "-y", "--no-install-recommends", "netcat-openbsd"},
		Bound: aptBound, Show: os.Stdout}.Run(ctx).Exits(0))
	for _, args := range [][]string{
		{"ip", "netns", "add", "lab"},
		{"ip", "link", "add", "veth0", "type", "veth", "peer", "name", "veth1"},
		{"ip", "link", "set", "veth1", "netns", "lab"},
		{"ip", "addr", "add", "10.250.0.1/24", "dev", "veth0"},
		{"ip", "link", "set", "veth0", "up"},
		{"ip", "netns", "exec", "lab", "ip", "addr", "add", "10.250.0.2/24", "dev", "veth1"},
		{"ip", "netns", "exec", "lab", "ip", "link", "set", "veth1", "up"},
		{"ip", "netns", "exec", "lab", "ip", "link", "set", "lo", "up"},
	} {
		e2e.Fatal(t, e2e.Run(ctx, args...).Exits(0))
	}
}

// aptIdle holds where neither of apt's daily services left its inactive state since the boot.
func aptIdle(ctx context.Context) error {
	var errs []error
	for _, unit := range []string{"apt-daily.service", "apt-daily-upgrade.service"} {
		exited, err := text(ctx, "systemctl", "show", "-P", "InactiveExitTimestampMonotonic", unit)
		if err == nil && exited != "0" {
			err = fmt.Errorf("%s ran: got InactiveExitTimestampMonotonic %s, want 0", unit, exited)
		}
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

// forwardPolicy checks Docker's forward policy (docker/README.md#the-forward-policy). Docker's
// first start may set it to drop, and the unit sets it back to accept. main's network namespace may
// take the host's forwarding, so its start need not. The case sets drop itself: the plan must then
// be due, and the setup must set accept.
func forwardPolicy(t *testing.T) {
	t.Helper()
	e2e.Check(t, "the plan finds nothing due, as a control", plan(0))
	e2e.Fatal(t, e2e.Run(t.Context(), "iptables", "-P", "FORWARD", "DROP").Exits(0))
	e2e.Check(t, "a policy at drop makes the plan due", plan(2))
	e2e.Must(t, "the setup runs", applies)
	e2e.Check(t, "Docker's forward policy is accept after the setup, with forwarding on", accepts)
	e2e.Check(t, "the plan finds nothing due after it", plan(0))
}

// accepts holds where the first line of iptables' FORWARD chain sets the policy accept, and the
// kernel forwards IPv4.
func accepts(ctx context.Context) error {
	rules, err := text(ctx, "iptables", "-S", "FORWARD")
	if err != nil {
		return err
	}
	policy, _, _ := strings.Cut(rules, "\n")
	forward, err := os.ReadFile("/proc/sys/net/ipv4/ip_forward")
	if err != nil {
		return err
	}
	return errors.Join(e2e.Equal(policy, "-P FORWARD ACCEPT"),
		e2e.Equal(strings.TrimSpace(string(forward)), "1"))
}
