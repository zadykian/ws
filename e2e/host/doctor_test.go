package host

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/internal/e2e"
)

const (
	// doctorLocal is the host tree's mise file of the job's own, which the notifier's cases write too.
	doctorLocal = "/opt/ws/ubuntu/host/mise.local.toml"
	// doctorBound bounds a run of the doctor, which runs each check of the host's.
	doctorBound = 5 * time.Minute
	// verdictBound bounds the wait for the doctor's verdict in its unit's journal, which may lag the
	// unit's end.
	verdictBound = 10 * time.Second
)

// rebootSkipped is a mise file that skips the doctor's check of a reboot, on Linux.
const rebootSkipped = `# The runner asks for a reboot that no job takes: the check skips on Linux.
[doctor.checks.reboot]
description = "an upgrade that needs a reboot has one scheduled"
run = "true"
timeout = "5s"
os = ["macos"]
`

// passes matches the doctor's line of a passing verdict.
var passes = regexp.MustCompile(`^the doctor passes$`)

// doctorChecks are the checks that the host's doctor lists.
var doctorChecks = []string{"services", "units", "failed", "reboot", "tailnet", "guests", "ikeward", "caddy", "gpu", "fans",
	"disks-smart", "disks-pool", "disks-space", "disks-snapshots"}

// doctor checks ws ubuntu host doctor after the guests' cases (ubuntu/roles/doctor/README.md). The
// runner's image may ask for a reboot that no job takes, so a mise file of the job's skips the check
// reboot there. It goes as the cases end, as the notifier's cases write their own and fail on this
// one.
func doctor(t *testing.T) {
	t.Helper()
	if _, err := os.Stat(doctorLocal); err == nil {
		e2e.Fatal(t, errors.New(doctorLocal+" stands before the cases"))
	}
	defer func() {
		if err := os.Remove(doctorLocal); err != nil && !errors.Is(err, fs.ErrNotExist) {
			t.Error(err)
		}
	}()
	if _, err := os.Stat("/run/reboot-required"); err == nil {
		e2e.Fatal(t, os.WriteFile(doctorLocal, []byte(rebootSkipped), 0o600))
		e2e.Fatal(t, os.Chmod(doctorLocal, 0o644)) //nolint:gosec // mise's file, which install -m 0644 wrote
	}
	e2e.Check(t, "the doctor passes on the set-up host", doctorPasses)
	e2e.Check(t, "the doctor's JSON lists each check, and none fails", func(ctx context.Context) error {
		r := e2e.Cmd{Args: []string{ws, "ubuntu", "host", "doctor", "--json"}, Bound: doctorBound}.Run(ctx)
		if err := r.Exits(0); err != nil {
			return err
		}
		return doctorVerdict([]byte(r.Stdout))
	})
	e2e.Check(t, "the doctor's timer waits for its hour", ran("systemctl", "is-active", "--quiet", "ws-doctor.timer"))
	e2e.Check(t, "the doctor's unit runs it, and it passes there", doctorUnit)
}

// doctorPasses runs the doctor. Where it fails, its error says what its checks' reads print, as mise
// discards a check's own output.
func doctorPasses(ctx context.Context) error {
	err := e2e.Cmd{Args: []string{ws, "ubuntu", "host", "doctor"}, Bound: doctorBound}.Run(ctx).Exits(0)
	if err == nil {
		return nil
	}
	reads := [][]string{
		{"systemctl", "list-units", "--state=failed", "--no-legend", "--plain"},
		{ws, "ubuntu", "host", "guests", "check"},
		{ws, "ubuntu", "host", "disks", "smart"},
		{ws, "ubuntu", "host", "disks", "space"},
		{ws, "ubuntu", "host", "disks", "snapshots"},
		{ws, "ubuntu", "host", "caddy", "check"},
		{ws, "ubuntu", "host", "nvidia", "check"},
		{ws, "ubuntu", "host", "fans", "check"},
	}
	_ = loud(ctx, e2e.Bound, reads[0]...)
	_ = e2e.Cmd{Args: []string{ws, "unit", "active"}, Dir: "/opt/ws/ubuntu/host", Show: os.Stdout}.Run(ctx)
	for _, read := range reads[1:] {
		_ = loud(ctx, e2e.Bound, read...)
	}
	return err
}

// doctorReport is what the doctor's JSON says of each check.
type doctorReport struct {
	Checks []struct {
		Name   string `json:"name"`
		Status string `json:"status"`
	} `json:"checks"`
	Errors json.RawMessage `json:"errors"`
}

// doctorVerdict holds where the report lists each check of the host's, none fails or errs, and the
// report holds no error.
func doctorVerdict(b []byte) error {
	var report doctorReport
	if err := json.Unmarshal(b, &report); err != nil {
		return fmt.Errorf("the doctor's JSON: %w", err)
	}
	if report.Errors == nil {
		return errors.New("the doctor's JSON holds no key errors")
	}
	listed := map[string]bool{}
	var failing []string
	for _, c := range report.Checks {
		listed[c.Name] = true
		if c.Status == "fail" || c.Status == "error" {
			failing = append(failing, c.Name)
		}
	}
	var lacking []string
	for _, name := range doctorChecks {
		if !listed[name] {
			lacking = append(lacking, name)
		}
	}
	slices.Sort(failing)
	errs := strings.TrimSpace(string(report.Errors))
	if !slices.Contains([]string{"null", "[]", "{}", `""`, "0", "false"}, errs) || len(lacking) > 0 || len(failing) > 0 {
		return fmt.Errorf("errors %s, missing %q, failing %q", errs, lacking, failing)
	}
	return nil
}

// doctorUnit runs the timer's service, whose doctor must pass in systemd's environment. The unit
// succeeds on any verdict, so the case reads the run's line of the verdict in the journal. On a fail
// it prints that run's journal whole, as the report outgrows a fixed count of lines.
func doctorUnit(ctx context.Context) error {
	err := e2e.Cmd{Args: []string{"systemctl", "start", "ws-doctor.service"}, Bound: doctorBound}.Run(ctx).Exits(0)
	if err == nil {
		var id string
		if id, err = text(ctx, "systemctl", "show", "-P", "InvocationID", "ws-doctor.service"); err == nil {
			if err = e2e.Poll(ctx, verdictBound, e2e.Step, holds(passes, "journalctl", "--no-pager", "-q", "-o", "cat",
				"_SYSTEMD_INVOCATION_ID="+id)); err == nil {
				return nil
			}
		}
	}
	id, _ := said(ctx, "systemctl", "show", "-P", "InvocationID", "ws-doctor.service")
	_ = loud(ctx, e2e.Bound, "journalctl", "--no-pager", "-q", "INVOCATION_ID="+id, "+", "_SYSTEMD_INVOCATION_ID="+id)
	return err
}

func TestDoctorVerdict(t *testing.T) {
	t.Parallel()
	all := `{"name": "` + strings.Join(doctorChecks, `", "status": "pass"}, {"name": "`) + `", "status": "pass"}`
	for _, c := range []struct {
		name, report string
		holds        bool
	}{
		{"each check passes", `{"checks": [` + all + `], "errors": []}`, true},
		{"a check skips", `{"checks": [` + all + `, {"name": "extra", "status": "skip"}], "errors": null}`, true},
		{"a check fails", `{"checks": [` + all + `, {"name": "extra", "status": "fail"}], "errors": []}`, false},
		{"a check errs", `{"checks": [` + all + `, {"name": "extra", "status": "error"}], "errors": []}`, false},
		{"a check is missing", `{"checks": [{"name": "services", "status": "pass"}], "errors": []}`, false},
		{"the report holds an error", `{"checks": [` + all + `], "errors": ["mise failed"]}`, false},
		{"the report holds no key errors", `{"checks": [` + all + `]}`, false},
	} {
		if err := doctorVerdict([]byte(c.report)); (err == nil) != c.holds {
			t.Errorf("%s: got %v, want it to hold: %t", c.name, err, c.holds)
		}
	}
}
