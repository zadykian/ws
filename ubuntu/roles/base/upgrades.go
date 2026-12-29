// Package base runs a machine's upgrades at night, once nothing works there, and keeps how long an
// upgrade or a reboot has waited (README.md#unattended-upgrades).
package base

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"time"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/ubuntu/work"
)

const (
	// rebootRequired is the file that a package makes where its upgrade needs a reboot.
	rebootRequired = "/run/reboot-required"
	// upgradeLimit bounds one service of apt's. Past it the service goes on, and the next hour
	// reads its stamp.
	upgradeLimit = time.Hour
	// shownItems is how many pieces of work a reason names.
	shownItems = 5
)

// aptSteps are Ubuntu's own services of a daily upgrade, in order. Each exits 0 where its apt fails, so
// its stamp tells the success. The first one is of files/20auto-upgrades, moved where a list came in.
var aptSteps = []struct{ unit, stamp, says string }{
	{"apt-daily.service", "/var/lib/apt/periodic/update-success-stamp", "apt-get update"},
	{"apt-daily-upgrade.service", "/var/lib/apt/periodic/upgrade-stamp", "/var/log/unattended-upgrades"},
}

// Night is one run of the night's upgrade.
type Night struct {
	M effect.Machine
	U effect.Units
	// Probe tells what the machine runs.
	Probe func(context.Context) work.Report
	// Reboots is set on a host. A guest runs its host's kernel, and never reboots for one.
	Reboots bool
	Now     time.Time
}

// Run upgrades an idle machine. It then reboots it where that is due and a second probe finds no
// work either. It returns a line for each outcome, and an error only where it could not keep
// its state: what waits is no failure, as the next hour tries again.
func (n Night) Run(ctx context.Context) ([]string, error) {
	load := loadWaits
	if n.Reboots {
		load = HostWaits
	}
	kept, err := load(n.M)
	if err != nil {
		return nil, err
	}
	r := n.Probe(ctx)
	kept.Probe = kept.Probe.next(n.Now, problem(r.Err))
	held := holds(r)
	kept.Upgrade = kept.Upgrade.next(n.Now, n.upgrade(ctx, held))
	due, err := n.rebootDue()
	if err != nil {
		return nil, err
	}
	now := due && held == "" && kept.Upgrade.Why == ""
	if now {
		// The upgrade may have taken long, and a guest may be amid its own.
		if r = n.Probe(ctx); r.Err != nil {
			kept.Probe = kept.Probe.next(n.Now, problem(r.Err))
		}
		if held = holds(r); held == "" {
			held = holds(work.Upkeep(n.M))
		}
		now = held == ""
	}
	kept.Reboot = kept.Reboot.next(n.Now, rebootWaits(due, now, held))
	if err := kept.save(n.M); err != nil {
		return nil, err
	}
	lines := kept.outcome()
	if !now {
		return lines, nil
	}
	if _, err := n.M.Run(ctx, "systemctl", "reboot"); err != nil {
		kept.Reboot.Why = oneLine(fmt.Sprintf("systemctl reboot failed: %v", err))
		return kept.outcome(), kept.save(n.M)
	}
	return append(lines, "the host reboots now"), nil
}

// rebootDue reports whether an upgrade asks this host for a reboot.
func (n Night) rebootDue() (bool, error) {
	if !n.Reboots {
		return false, nil
	}
	return stands(n.M, rebootRequired)
}

// upgrade runs what the night's upgrade lacks, unless held names what forbids it. It returns why the
// upgrade still waits, or nothing after a success.
func (n Night) upgrade(ctx context.Context, held string) string {
	for _, s := range aptSteps {
		if n.stamped(ctx, s.stamp) {
			continue
		}
		if held != "" {
			return held
		}
		bounded, cancel := context.WithTimeout(ctx, upgradeLimit)
		err := n.U.Start(bounded, s.unit)
		cancel()
		if n.stamped(ctx, s.stamp) {
			continue
		}
		why := s.unit + " did not succeed: " + s.says + " says why"
		if err != nil {
			why = oneLine(fmt.Sprintf("%s: %v", why, err))
		}
		return why
	}
	return ""
}

// stamped reports whether the stamp moved on the run's date in UTC, so that a service works once a day.
// A run by hand may pass midnight, so the next date counts too. A later one is of a clock that was wrong.
func (n Night) stamped(ctx context.Context, stamp string) bool {
	out, err := n.M.Run(ctx, "date", "-u", "-r", stamp, "+%F")
	day := strings.TrimSpace(string(out))
	return err == nil && (day == date(n.Now) || day == date(n.Now.AddDate(0, 0, 1)))
}

// rebootWaits returns why a due reboot waits, or nothing where none is due.
func rebootWaits(due, now bool, held string) string {
	switch {
	case !due:
		return ""
	case now:
		return "the host was told to reboot"
	case held != "":
		return held
	}
	return "the upgrade comes first"
}

// holds returns the reason that a probe gives to wait, or nothing where the machine is idle.
func holds(r work.Report) string {
	if r.Err != nil {
		return problem(r.Err)
	}
	var names []string
	for i, item := range r.Items {
		if i == shownItems {
			names = append(names, fmt.Sprintf("and %d more", len(r.Items)-i))
			break
		}
		names = append(names, item.String())
	}
	return strings.Join(names, "; ")
}

// problem returns the text of a failed probe, or nothing where it did not fail.
func problem(err error) string {
	if err == nil {
		return ""
	}
	return oneLine(fmt.Sprintf("the probe failed: %v", err))
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

func stands(m effect.Machine, path string) (bool, error) {
	_, err := m.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}
