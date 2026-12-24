package base

import (
	"slices"
	"testing"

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
