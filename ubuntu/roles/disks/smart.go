package disks

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/ubuntu/fault"
)

// smartUnit is smartmontools' unit, which skips itself on a virtual machine.
const smartUnit = "smartmontools.service"

// Smart reads each drive's SMART health. A fault is a drive that reports itself failing, or whose
// read is no JSON. A note is a drive with no status, or a host where smartd's unit skipped itself,
// which reads no drive. smartctl's exit is a bit mask that a drive's state sets, so its JSON is read
// whatever the exit.
func Smart(ctx context.Context, m effect.Machine) (faults []fault.Fault, notes []string, err error) {
	if skipped, err := smartSkipped(ctx, m); err != nil || skipped {
		if skipped {
			notes = []string{"smartd's unit is skipped, as on a virtual machine"}
		}
		return nil, notes, err
	}
	out, runErr := m.Run(ctx, "smartctl", "--scan", "-j")
	var scan struct {
		Devices []struct {
			Name string `json:"name"`
			Type string `json:"type"`
		} `json:"devices"`
	}
	if err := json.Unmarshal(out, &scan); err != nil {
		return nil, nil, smartError("smartctl --scan", runErr, err)
	}
	if len(scan.Devices) == 0 {
		return nil, []string{"smartctl finds no drive"}, nil
	}
	for _, d := range scan.Devices {
		// A drive in standby stays asleep, as smartd leaves it, and gives no status.
		out, runErr := m.Run(ctx, "smartctl", "-H", "-j", "-n", "standby", "-d", d.Type, d.Name)
		var health struct {
			Status   *struct{ Passed bool } `json:"smart_status"`
			Smartctl struct {
				Messages []struct{ String string } `json:"messages"`
			} `json:"smartctl"`
		}
		if err := json.Unmarshal(out, &health); err != nil {
			faults = append(faults, fault.Fault{Subject: d.Name, Text: smartError("smartctl -H "+d.Name, runErr, err).Error()})
			continue
		}
		switch {
		case health.Status == nil:
			note := d.Name + ": no SMART status"
			if msgs := health.Smartctl.Messages; len(msgs) > 0 {
				note += " (" + msgs[0].String + ")"
			}
			notes = append(notes, note)
		case !health.Status.Passed:
			faults = append(faults, fault.Fault{Subject: d.Name, Text: d.Name + ": SMART reports the drive failing"})
		}
	}
	return faults, notes, nil
}

// smartSkipped reports whether systemd skipped smartd's unit by its condition. A unit that never
// started holds no result, so its drives are read.
func smartSkipped(ctx context.Context, m effect.Machine) (bool, error) {
	out, err := m.Run(ctx, "systemctl", "show", "-p", "ConditionResult", "-p", "ConditionTimestampMonotonic", smartUnit)
	if err != nil {
		return false, err
	}
	props := map[string]string{}
	for line := range strings.Lines(string(out)) {
		k, v, _ := strings.Cut(strings.TrimSpace(line), "=")
		props[k] = v
	}
	checked := props["ConditionTimestampMonotonic"] != "" && props["ConditionTimestampMonotonic"] != "0"
	return checked && props["ConditionResult"] == "no", nil
}

// smartError is a read of smartctl's whose output was no JSON, with the command's own error where
// it failed.
func smartError(what string, runErr, jsonErr error) error {
	if runErr != nil {
		return fmt.Errorf("%s: %w", what, runErr)
	}
	return fmt.Errorf("%s: its output is no JSON: %w", what, jsonErr)
}
