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

// header is the first line of each file that ws writes.
const header = "# Written by github.com/zadykian/ws, whose next run replaces any change made here.\n"

// gitFile is the file of git's tokens that a guest's own secrets task once wrote.
const gitFile = "/etc/ws/git-tokens.toml"

// guestSecrets checks what main keeps of the secrets. A guest's secrets are its host's, and a guest
// runs no secrets task: its run removes the files that its own task once wrote, but one by hand.
func guestSecrets(t *testing.T) {
	t.Helper()
	ctx := t.Context()
	// The files of old: the clone, git's tokens, the shell's file, gh's token file and claude.env.
	// The login of gh held a token too (ubuntu/roles/devtools/README.md#gh).
	e2e.Fatal(t, os.Mkdir("/var/lib/ws/secrets", 0o700))
	e2e.Fatal(t, os.MkdirAll("/root/.config/gh", 0o700))
	for _, f := range []struct {
		file, body string
		mode       os.FileMode
	}{
		{"/var/lib/ws/secrets/fnox.toml", "", 0o644},
		{gitFile, header + "[\"https://git.invalid\"]\ntoken = \"ci-old\"\n", 0o600},
		{"/etc/ws/env", header + "export OTEL_CLAUDE_EXPORTER_OTLP_ENDPOINT=x\n", 0o644},
		{"/etc/ws/gh-token", header + "old\n", 0o644},
		{"/etc/otelcol-contrib/claude.env", header + "OTEL_CLAUDE_EXPORTER_OTLP_ENDPOINT=https://old.invalid:4317\n", 0o644},
		{"/root/.config/gh/hosts.yml", "github.com:\n    oauth_token: ci-old-token\n    user: ci\n", 0o600},
	} {
		e2e.Fatal(t, os.WriteFile(f.file, []byte(f.body), f.mode))
	}
	e2e.Check(t, "the files of old make the plan due", plan(2))
	e2e.Must(t, "the setup runs over the files of old", applies)
	e2e.Check(t, "the run over the files of old leaves root's git no credential program", refused("git", "config", "--get-regexp", "^credential[.]"))
	e2e.Check(t, "the plan finds nothing due after the run", plan(0))
	// A tokens' file by hand stops the run, and nothing is due once it goes.
	e2e.Fatal(t, os.WriteFile(gitFile, []byte("# by hand\n"), 0o600))
	_ = e2e.Cmd{Args: []string{ws, "ubuntu", "guest", "setup", "--in-place"}, Bound: setupBound}.Run(ctx)
	e2e.Fatal(t, os.Remove(gitFile))
	e2e.Check(t, "the plan finds nothing due once it goes", plan(0))
}
