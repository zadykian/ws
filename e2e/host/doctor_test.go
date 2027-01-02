package host

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/internal/e2e"
)

const (
	// doctorBound bounds a run of the doctor, which runs each check of the host's.
	doctorBound = 5 * time.Minute
	// readBound bounds a check's read, as the longest timeout of a check does.
	readBound = 2 * time.Minute
	// verdictBound bounds the wait for the doctor's verdict in its unit's journal, which may lag the
	// unit's end.
	verdictBound = 10 * time.Second
)

// passes matches the doctor's line of a passing verdict.
var passes = regexp.MustCompile(`^the doctor passes$`)

// gitProxyAnswers prints the answer at each guest's socket of gh's, then the journal's cause of a 502.
const gitProxyAnswers = `for s in /run/ws/guests/*/git-proxy-gh.sock; do
	curl -sS -o /dev/null -m 10 -w "$s: %{http_code}\n" --unix-socket "$s" http://api.github.com/rate_limit
done
journalctl -u 'ws-git-proxy*' -n 50 -o cat --no-pager`

// doctorReads are the checks that the host's doctor lists, each with the read that says why it fails,
// as mise discards a check's own output.
var doctorReads = map[string]e2e.Cmd{
	"services":          {Args: []string{"mise", "-C", "/opt/ws/ubuntu/host", "bootstrap", "services", "status", "--missing"}},
	"units":             {Args: []string{ws, "unit", "active"}, Dir: "/opt/ws/ubuntu/host"},
	"failed":            {Args: []string{"systemctl", "list-units", "--state=failed", "--no-legend", "--plain"}},
	"reboot":            {Args: []string{ws, "ubuntu", "host", "upgrades", "check"}},
	"tailnet":           {Args: []string{ws, "ubuntu", "host", "tailscale", "check"}},
	"guests":            {Args: []string{ws, "ubuntu", "host", "guests", "check"}},
	"ikeward":           {Args: []string{ws, "ubuntu", "host", "ikeward", "status"}},
	"caddy-certificate": {Args: []string{ws, "ubuntu", "host", "caddy", "certificate"}},
	"caddy-record":      {Args: []string{ws, "ubuntu", "host", "caddy", "record"}},
	"git-proxy":         {Args: []string{"sh", "-c", gitProxyAnswers}},
	"gpu":               {Args: []string{ws, "ubuntu", "host", "nvidia", "check"}},
	"fans":              {Args: []string{ws, "ubuntu", "host", "fans", "check"}},
	"disks-smart":       {Args: []string{ws, "ubuntu", "host", "disks", "smart"}},
	"disks-pool":        {Args: []string{"zpool", "status", "-v", "ws"}},
	"disks-space":       {Args: []string{ws, "ubuntu", "host", "disks", "space"}},
	"disks-snapshots":   {Args: []string{ws, "ubuntu", "host", "disks", "snapshots"}},
}

// doctorChecks are the names of doctorReads, sorted.
var doctorChecks = slices.Sorted(maps.Keys(doctorReads))

// sayFailed prints the report of a doctor that fails, which alone holds mise's own errors and a
// check's timeout. Then it prints what the read of each named check says, and how the read ended.
func sayFailed(ctx context.Context, report string, names []string) {
	fmt.Println(strings.TrimRight(report, "\n"))
	for _, name := range names {
		read, ok := doctorReads[name]
		if !ok {
			continue
		}
		read.Bound, read.Show = readBound, os.Stdout
		fmt.Printf("the check %s, by %s:\n", name, strings.Join(read.Args, " "))
		r := read.Run(ctx)
		if err := r.Ended(); err != nil {
			fmt.Printf("%s: %v\n", name, err)
			continue
		}
		fmt.Printf("%s: exit code %d\n", name, r.Code)
	}
}

// failedChecks gives the names in the line of a failing verdict, as ws ubuntu host notify doctor
// prints it.
func failedChecks(printed string) []string {
	for line := range strings.Lines(printed) {
		if names, ok := strings.CutPrefix(strings.TrimSuffix(line, "\n"), "the doctor fails: "); ok {
			return strings.Split(names, ", ")
		}
	}
	return nil
}

// doctor checks ws ubuntu host doctor after the guests' cases (ubuntu/roles/doctor/README.md).
func doctor(t *testing.T) {
	t.Helper()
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

// doctorPasses runs the doctor. Where it fails, the case prints its report and the read of each
// check.
func doctorPasses(ctx context.Context) error {
	r := e2e.Cmd{Args: []string{ws, "ubuntu", "host", "doctor"}, Bound: doctorBound}.Run(ctx)
	err := r.Exits(0)
	if err != nil {
		sayFailed(ctx, r.Stdout, doctorChecks)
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

func TestFailedChecks(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		printed string
		want    []string
	}{
		{"the doctor fails: guests\nthe verdict is sent to the host's bot\n", []string{"guests"}},
		{"the doctor fails: guests, reboot\n", []string{"guests", "reboot"}},
		{"the doctor passes\n", nil},
	} {
		if got := failedChecks(c.printed); !slices.Equal(got, c.want) {
			t.Errorf("failedChecks(%q) = %q, want %q", c.printed, got, c.want)
		}
	}
}
