package host

import (
	"context"
	"regexp"
	"slices"
	"testing"

	"github.com/zadykian/ws/e2e/probe"
	"github.com/zadykian/ws/internal/e2e"
)

// noCore crashes a shell that raised its own limit of cores, in a directory of its own, and holds
// where neither that directory nor /var/crash gained a file. It runs on the host and in main alike.
const noCore = `dir=$(mktemp -d)
crashes=$(ls -A /var/crash 2>/dev/null || true)
(cd "$dir" && bash -c 'ulimit -c unlimited 2>/dev/null; kill -SEGV $$') || true
[ -z "$(ls -A "$dir")" ] && [ "$(ls -A /var/crash 2>/dev/null || true)" = "$crashes" ]`

// base checks the host's base system: apt's timers and its reboot, cores, zram, the TCP timers and Fresh. A crash
// leaves no core, though root raises its own limit: the pipe to false keeps none, and apport, masked,
// writes none to /var/crash. The same holds in a guest, whose core settings are the host's.
func base(t *testing.T) {
	t.Helper()
	e2e.Check(t, "unattended-upgrades reboots no host of its own accord", holds(
		regexp.MustCompile(regexp.QuoteMeta(`Unattended-Upgrade::Automatic-Reboot "false";`)), "apt-config", "dump"))
	for _, on := range []struct {
		name string
		in   []string
	}{{"the host", nil}, {"main", inMain()}} {
		e2e.Check(t, "Ubuntu's own upgrade timers are masked on "+on.name, func(ctx context.Context) error {
			got, err := said(ctx, append(slices.Clone(on.in), "systemctl", "is-enabled", "apt-daily.timer", "apt-daily-upgrade.timer")...)
			if err != nil {
				return err
			}
			return e2e.Equal(got, "masked\nmasked")
		})
		// The runner's image keeps them off, so main alone shows the mask of a timer that runs.
		e2e.Check(t, "the mask leaves neither timer failed on "+on.name, func(ctx context.Context) error {
			// is-active exits 3 on a unit that is not.
			got, err := said(ctx, append(slices.Clone(on.in), "systemctl", "is-active", "apt-daily.timer", "apt-daily-upgrade.timer")...)
			if err != nil {
				return err
			}
			return e2e.Equal(got, "inactive\ninactive")
		})
		e2e.Check(t, "ws's upgrade timer waits for its night on "+on.name,
			ran(append(slices.Clone(on.in), "systemctl", "is-active", "--quiet", "ws-upgrade.timer")...))
	}
	e2e.Check(t, "apport is masked", func(ctx context.Context) error {
		// is-enabled exits 1 on a masked unit.
		got, err := said(ctx, "systemctl", "is-enabled", "apport.service")
		if err != nil {
			return err
		}
		return e2e.Equal(got, "masked")
	})
	e2e.Check(t, "a crash on the host leaves no core", ran("bash", "-c", noCore))
	e2e.Check(t, "a crash in the guest leaves no core", ran(inMain("bash", "-c", noCore)...))
	e2e.Check(t, "zram is the one swap", printing("/dev/zram0", "swapon", "--show=NAME", "--noheadings"))
	e2e.Check(t, "the host's TCP timers outlast a sleeping Mac", printing("86400\n255",
		"cat", "/proc/sys/net/ipv4/tcp_keepalive_time", "/proc/sys/net/ipv4/tcp_retries2"))
	e2e.Check(t, "13 waagent swaps to no file", noAgentSwap)
	e2e.Script(t, "Fresh loads its config, and a login shell names it the editor", func(t *testing.T) {
		// Fresh loads a malformed config with its defaults and exits 0, so this reads what it loaded.
		e2e.Check(t, "Fresh loads the config that ws wrote", func(ctx context.Context) error {
			r := e2e.Cmd{Args: []string{"fresh", "--cmd", "config", "show"}}.Run(ctx)
			if err := r.Exits(0); err != nil {
				return err
			}
			return probe.FreshConfig("/root/.config/fresh/config.json", r.Stdout)
		})
		// A login zsh reads /etc/profile.d/ws-editor.sh by ~/.zprofile, which names ws's Fresh the editor.
		e2e.Check(t, "a login shell's editor is ws's Fresh", printing("fresh fresh /usr/local/bin/fresh",
			"env", "-u", "EDITOR", "-u", "VISUAL", "zsh", "-lc", `echo "$EDITOR $VISUAL $(command -v fresh)"`))
	})
}
