package host

import (
	"context"
	"errors"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/e2e/probe"
	"github.com/zadykian/ws/internal/e2e"
)

// noCore crashes a shell that raised its own limit of cores, in a directory of its own, and holds
// where neither that directory nor /var/crash gained a file. It runs on the host and in main alike.
const noCore = `dir=$(mktemp -d)
crashes=$(ls -A /var/crash 2>/dev/null || true)
(cd "$dir" && bash -c 'ulimit -c unlimited 2>/dev/null; kill -SEGV $$') || true
[ -z "$(ls -A "$dir")" ] && [ "$(ls -A /var/crash 2>/dev/null || true)" = "$crashes" ]`

// takesOrigins holds where a dry run, which downloads each waiting upgrade, bars neither origin. It
// names in debug lines alone the indexes that it bars, as Ubuntu's updates and backports, so none
// means no proof.
func takesOrigins(ctx context.Context) error {
	r := e2e.Cmd{Args: []string{"unattended-upgrade", "--dry-run", "--debug"}, Bound: 10 * time.Minute, Show: os.Stdout}.Run(ctx)
	if err := r.Exits(0); err != nil {
		return err
	}
	barred := regexp.MustCompile(`(?m)^.*Marking not allowed.*$`).FindAllString(r.Stdout, -1)
	if len(barred) == 0 {
		return errors.New("unattended-upgrade --debug names no index that it bars")
	}
	for _, line := range barred {
		if strings.Contains(line, "pkgs.zabbly.com") || strings.Contains(line, "download.docker.com") {
			return fmt.Errorf("unattended-upgrade bars an origin that ws allows: %s", line)
		}
	}
	return nil
}

// base checks the host's base system: apt's timers and its reboot, cores, zram, the TCP timers and Fresh. A crash
// leaves no core, though root raises its own limit: the pipe to false keeps none, and apport, masked,
// writes none to /var/crash. The same holds in a guest, whose core settings are the host's.
func base(t *testing.T) {
	t.Helper()
	e2e.Check(t, "unattended-upgrades reboots no host of its own accord", holds(
		regexp.MustCompile(regexp.QuoteMeta(`Unattended-Upgrade::Automatic-Reboot "false";`)), "apt-config", "dump"))
	for _, on := range []struct {
		name, tree string
		in         []string
	}{{"the host", "/opt/ws/ubuntu/host", nil}, {"main", "/opt/ws/ubuntu/guest", inMain()}} {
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
		// The job's values turn the timer off, which a fresh machine's never was. So the case enables it
		// first, and never starts it: a start across a quarter past would upgrade the runner.
		e2e.Check(t, "ws turns its upgrade timer off on "+on.name, func(ctx context.Context) error {
			// ws unit picks its side by the directory mise runs in.
			if err := e2e.Run(ctx, append(slices.Clone(on.in), "sh", "-c",
				"systemctl enable ws-upgrade.timer && cd "+on.tree+" && exec "+ws+" unit write service/base-upgrade")...).Exits(0); err != nil {
				return err
			}
			// is-enabled exits 1 on a disabled unit, and is-active 3 on one that is not.
			got, err := said(ctx, append(slices.Clone(on.in), "sh", "-c",
				"systemctl is-enabled ws-upgrade.timer; systemctl is-active ws-upgrade.timer; "+
					"systemctl show -P TimersCalendar ws-upgrade.timer | sed 's/ ;.*//'")...)
			if err != nil {
				return err
			}
			return e2e.Equal(got, "disabled\ninactive\n{ OnCalendar=*-*-* 00..04:15:00 UTC")
		})
		e2e.Check(t, "apt gives Docker's hook its settings on "+on.name, holds(
			regexp.MustCompile(regexp.QuoteMeta(`DPkg::Tools::Options::/usr/local/bin/ws::Version "3";`)),
			append(slices.Clone(on.in), "apt-config", "dump")...))
	}
	for _, index := range []string{"https://pkgs.zabbly.com/incus/lts-7.0 ", "https://download.docker.com/linux/ubuntu "} {
		e2e.Check(t, "apt holds the index of "+strings.TrimSpace(index), holds(regexp.MustCompile(regexp.QuoteMeta(index)), "apt-cache", "policy"))
	}
	e2e.Check(t, "unattended-upgrades takes Incus's origin and Docker's", takesOrigins)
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
	e2e.Check(t, "the kernel keeps no core, and its TCP timers outlast a sleeping Mac", printing("0\n|/bin/false\n86400\n255",
		"cat", "/proc/sys/fs/suid_dumpable", "/proc/sys/kernel/core_pattern",
		"/proc/sys/net/ipv4/tcp_keepalive_time", "/proc/sys/net/ipv4/tcp_retries2"))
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
