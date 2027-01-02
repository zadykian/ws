package base

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strings"
	"time"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/ubuntu/fault"
	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
)

const (
	// WaitsFile holds what the night's runs left waiting, and for how many nights.
	WaitsFile = "/var/lib/ws/upgrades.json"
	// maxNights is how many nights in a row may leave the same undone.
	maxNights = 3
	// nightEnds is the hour, in UTC, by which a night's last run, of 04:15, has had its turn.
	nightEnds = 5
	// bootID names the boot that the machine runs.
	bootID = "/proc/sys/kernel/random/boot_id"
)

// wait is what a night left undone. A Why of "" waits for nothing.
type wait struct {
	// Nights counts the nights in a row that left it undone. The newest is Last's, the newest run's
	// time. A night that the machine was off through does not count.
	Nights int       `json:"nights"`
	Last   time.Time `json:"last,omitzero"`
	Why    string    `json:"why"`
}

// next returns the wait after a run at now. A night's hours share its date in UTC, so they count
// once.
func (w wait) next(now time.Time, why string) wait {
	if why == "" {
		return wait{}
	}
	if date(w.Last) != date(now) {
		w.Nights++
	}
	w.Last, w.Why = now, why
	return w
}

// date returns the day of t in UTC, the zone of the timer's hours.
func date(t time.Time) string { return t.UTC().Format(time.DateOnly) }

// Waits is what a machine has waited for.
type Waits struct {
	Upgrade wait `json:"upgrade"`
	Reboot  wait `json:"reboot"`
	Probe   wait `json:"probe"`
	// Boot is the boot that a host's last run saw, and that Reboot waits to end.
	Boot string `json:"boot,omitempty"`
}

// HostWaits returns what this host waits for. A reboot that came since the last run waits no more, and
// what this boot asks for counts its own nights.
func HostWaits(m effect.Machine) (Waits, error) {
	w, err := loadWaits(m)
	if err != nil {
		return w, err
	}
	id, err := m.ReadFile(bootID)
	if err != nil {
		return w, err
	}
	if boot := strings.TrimSpace(string(id)); boot != w.Boot {
		w.Reboot, w.Boot = wait{}, boot
	}
	return w, nil
}

// Overdue returns a line for each wait of the machine that maxNights whole nights left, as faults,
// and for each younger one, as notes. short is the machine in a fault's subject.
func (w Waits) Overdue(machine, short string, now time.Time) (faults []fault.Fault, notes []string) {
	for _, held := range []struct {
		name, what string
		wait
	}{{"upgrade", "an upgrade has waited", w.Upgrade}, {"reboot", "a reboot has waited", w.Reboot}, {"probe", "the probe has failed for", w.Probe}} {
		if held.Why == "" {
			continue
		}
		span := "1 night"
		if held.Nights != 1 {
			span = fmt.Sprintf("%d nights", held.Nights)
		}
		line := fmt.Sprintf("%s: %s %s: %s", machine, held.what, span, wire.Printable(held.Why))
		if held.whole(now) >= maxNights {
			faults = append(faults, fault.Fault{Subject: short + ": " + held.name, Text: line})
		} else {
			notes = append(notes, line)
		}
	}
	return faults, notes
}

// whole returns the count of the nights without the newest while that one lasts, as a later hour of
// it may still do the work.
func (w wait) whole(now time.Time) int {
	y, m, d := w.Last.UTC().Date()
	if now.Before(time.Date(y, m, d, nightEnds, 0, 0, 0, time.UTC)) {
		return w.Nights - 1
	}
	return w.Nights
}

// ParseWaits reads the text of a WaitsFile, empty where no night has run.
func ParseWaits(text []byte) (Waits, error) {
	var w Waits
	if len(text) == 0 {
		return w, nil
	}
	if err := json.Unmarshal(text, &w); err != nil {
		return w, fmt.Errorf("%s does not parse: %w; remove it, and the next night counts anew", WaitsFile, err)
	}
	return w, nil
}

func loadWaits(m effect.Machine) (Waits, error) {
	text, err := m.ReadFile(WaitsFile)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return Waits{}, err
	}
	return ParseWaits(text)
}

func (w Waits) save(m effect.Machine) error {
	dir := path.Dir(WaitsFile)
	made, err := stands(m, dir)
	if err == nil && !made {
		err = m.Mkdir(dir, 0o755)
	}
	if err != nil {
		return err
	}
	text, err := json.Marshal(w)
	if err != nil {
		return err
	}
	return m.WriteAtomic(WaitsFile, append(text, '\n'), effect.Attrs{Mode: 0o644})
}

// outcome returns a run's lines, which its journal keeps.
func (w Waits) outcome() []string {
	lines := []string{"the upgrade is done"}
	if w.Upgrade.Why != "" {
		lines[0] = "the upgrade waits: " + w.Upgrade.Why
	}
	if w.Reboot.Why != "" {
		lines = append(lines, "the reboot waits: "+w.Reboot.Why)
	}
	return lines
}
