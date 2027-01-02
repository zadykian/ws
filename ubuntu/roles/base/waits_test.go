package base

import (
	"slices"
	"testing"
	"time"

	"github.com/zadykian/ws/ubuntu/fault"
	"github.com/zadykian/ws/ubuntu/work"
)

// The hours of a night count once, a night that ends the wait clears it, and a night that the
// machine was off through adds none.
func TestRunCountsTheNights(t *testing.T) {
	t.Parallel()
	m, u := machineOf(), &apt{}
	m.Files[rebootRequired] = nil
	for _, c := range []struct {
		day, hour               int
		probe                   work.Report
		upgrade, reboot, probed int
	}{
		{24, 2, busy, 1, 1, 0}, {24, 3, busy, 1, 1, 0}, {25, 2, failed, 2, 2, 1}, {28, 2, failed, 3, 3, 2}, {28, 3, busy, 3, 3, 0},
	} {
		run(t, host(m, u, at(c.day, c.hour), c.probe))
		w, err := loadWaits(m)
		if err != nil || w.Upgrade.Nights != c.upgrade || w.Reboot.Nights != c.reboot || w.Probe.Nights != c.probed {
			t.Errorf("the %d at %d: %+v, %v; want %d nights for the upgrade, %d for the reboot, %d for the probe",
				c.day, c.hour, w, err, c.upgrade, c.reboot, c.probed)
		}
	}
	// A reboot by hand clears the file, and an idle hour upgrades.
	delete(m.Files, rebootRequired)
	run(t, host(m, u, at(28, 4), idle))
	if w, err := loadWaits(m); err != nil || w != (Waits{Boot: "one"}) {
		t.Errorf("after an idle hour: %+v, %v; want nothing waiting", w, err)
	}
}

// A state that does not parse stops the run before it acts, or the nights would count from none.
func TestRunRefusesABrokenState(t *testing.T) {
	t.Parallel()
	m, u := machineOf(), &apt{}
	m.Files[WaitsFile] = []byte("{")
	if lines, err := host(m, u, at(24, 2), idle).Run(t.Context()); err == nil || len(u.Calls) != 0 {
		t.Errorf("lines %q, err %v, calls %q; want an error and no upgrade", lines, err, u.Calls)
	}
}

// A night's runs count once by their date in UTC, where a clock to the east shows two dates.
func TestNextCountsANightByItsDateInUTC(t *testing.T) {
	t.Parallel()
	first := time.Date(2026, 12, 24, 22, 15, 0, 0, time.FixedZone("east", 5*60*60))
	w := wait{}.next(first, "x").next(first.Add(2*time.Hour), "x")
	if w.Nights != 1 {
		t.Errorf("two runs of one date in UTC count %d nights, want 1", w.Nights)
	}
	if w = w.next(first.AddDate(0, 0, 1), "x"); w.Nights != 2 {
		t.Errorf("a run of the next date counts %d nights, want 2", w.Nights)
	}
}

// A wait of three whole nights is a fault, and a younger one a note. The night that lasts counts
// once its last hour has had its turn, in UTC: the clock that kept last shows the date before.
func TestOverdueFailsAfterThreeWholeNights(t *testing.T) {
	t.Parallel()
	west := time.FixedZone("west", -5*60*60)
	last := time.Date(2026, 12, 24, 22, 15, 0, 0, west)
	for _, c := range []struct {
		name   string
		waits  Waits
		now    time.Time
		faults []fault.Fault
		notes  []string
	}{
		{name: "nothing waits", now: last},
		{"two nights", Waits{Upgrade: wait{2, last, "x"}}, last.AddDate(0, 0, 9), nil, []string{"the guest main: an upgrade has waited 2 nights: x"}},
		{"the third lasts", Waits{Upgrade: wait{3, last, "x"}}, last.Add(time.Hour), nil, []string{"the guest main: an upgrade has waited 3 nights: x"}},
		{"the third is over", Waits{Upgrade: wait{3, last, "x"}}, last.Add(2 * time.Hour), []fault.Fault{{Subject: "main: upgrade", Text: "the guest main: an upgrade has waited 3 nights: x"}}, nil},
		{"the fourth lasts", Waits{Reboot: wait{4, last, "x"}}, last.Add(time.Hour), []fault.Fault{{Subject: "main: reboot", Text: "the guest main: a reboot has waited 4 nights: x"}}, nil},
		{"each kind", Waits{Upgrade: wait{3, last, "a"}, Reboot: wait{1, last, "b"}, Probe: wait{3, last, "c\x1b[2J"}}, last.AddDate(0, 0, 1),
			[]fault.Fault{{Subject: "main: upgrade", Text: "the guest main: an upgrade has waited 3 nights: a"}, {Subject: "main: probe", Text: "the guest main: the probe has failed for 3 nights: c?[2J"}},
			[]string{"the guest main: a reboot has waited 1 night: b"}},
	} {
		faults, notes := c.waits.Overdue("the guest main", "main", c.now)
		if !slices.Equal(faults, c.faults) || !slices.Equal(notes, c.notes) {
			t.Errorf("%s: faults %q, notes %q; want %q and %q", c.name, faults, notes, c.faults, c.notes)
		}
	}
}

// A reboot ends the wait for one, whoever made it. A new need of the new boot counts from its own first
// night.
func TestAWaitForARebootEndsWithItsBoot(t *testing.T) {
	t.Parallel()
	m, u := machineOf(), &apt{}
	m.Files[rebootRequired] = nil
	run(t, host(m, u, at(22, 6), busy))
	run(t, host(m, u, at(23, 6), busy))
	if lines := run(t, host(m, u, at(24, 6), idle, idle)); !slices.Contains(lines, "the host reboots now") {
		t.Fatalf("lines %q, want the reboot", lines)
	}
	if w, err := HostWaits(m); err != nil || w.Reboot.Nights != 3 {
		t.Errorf("before the boot: %+v, %v; want 3 nights for the reboot", w, err)
	}
	m.Files[bootID] = []byte("two\n")
	if w, err := HostWaits(m); err != nil || w.Reboot != (wait{}) {
		t.Errorf("after it: %+v, %v; want no wait for a reboot", w, err)
	}
	run(t, host(m, u, at(25, 6), busy))
	if w, err := HostWaits(m); err != nil || w.Reboot.Nights != 1 || w.Upgrade.Nights != 1 {
		t.Errorf("a night later: %+v, %v; want a night for each", w, err)
	}
}
