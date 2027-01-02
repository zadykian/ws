package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/fault"
)

// checkedHost is a host whose doctor's run leaves the files of wrote, by the checks' names, as its
// checks do.
type checkedHost struct {
	*effecttest.Machine
	wrote map[string][]string
}

func (h checkedHost) RunShown(ctx context.Context, root bool, name string, args ...string) ([]byte, error) {
	for check, subjects := range h.wrote {
		h.Files[path.Join(fault.Dir, check)] = []byte(strings.Join(subjects, "\n") + "\n")
	}
	return h.Machine.RunShown(ctx, root, name, args...)
}

// runVerdict runs notify doctor as root on h, whose checks of hints fail.
func runVerdict(t *testing.T, h checkedHost, hints map[string]string) {
	t.Helper()
	type check struct {
		Name   string `json:"name"`
		Status string `json:"status"`
		Hint   string `json:"hint"`
	}
	report := struct {
		Errors []string `json:"errors"`
		Checks []check  `json:"checks"`
	}{Errors: []string{}}
	for _, name := range slices.Sorted(maps.Keys(hints)) {
		report.Checks = append(report.Checks, check{name, "fail", hints[name]})
	}
	text, err := json.Marshal(report)
	if err != nil {
		t.Fatal(err)
	}
	doctorSays(h.Machine, string(text), 1)
	p := fakeProcess()
	p.Machine, p.Euid = h, 0
	if status, _, stderr := runWs(p, "", "ubuntu", "host", "notify", "doctor"); status != 0 {
		t.Fatalf("status = %d, stderr %q; want 0", status, stderr)
	}
}

// A second guest's fault under a red check sends, and so does a guest's recovery. A check that times
// out writes no file, and shows no subject of the run before.
func TestNotifyDoctorTellsASecondFault(t *testing.T) {
	t.Parallel()
	srv, texts := botAPI(t, http.StatusOK)
	h := checkedHost{notifyHost(srv.URL), map[string][]string{}}
	const docker = "main: docker.service failed"
	for _, c := range []struct {
		name     string
		subjects []string
		sent     []string
	}{
		{"a guest's fault", []string{docker}, []string{"box: the doctor fails:\n- guests (" + docker + "): h"}},
		{"the same", []string{docker}, nil},
		{"a second guest's", []string{docker, "lab: down"},
			[]string{"box: new: guests (lab: down)\nthe doctor fails:\n- guests (" + docker + "; lab: down): h"}},
		{"the first one's end", []string{"lab: down"},
			[]string{"box: ended: guests (" + docker + ")\nthe doctor fails:\n- guests (lab: down): h"}},
		{"a timeout", nil, []string{"box: new: guests\nended: guests (lab: down)\nthe doctor fails:\n- guests: h"}},
	} {
		h.wrote["guests"] = c.subjects
		if c.subjects == nil {
			delete(h.wrote, "guests")
		}
		*texts = nil
		runVerdict(t, h, map[string]string{"guests": "h"})
		if !slices.Equal(*texts, c.sent) {
			t.Errorf("%s: sent %q, want %q", c.name, *texts, c.sent)
		}
	}
}

// A run with no report read no check, so it ends no fault that stands. The next good run tells what
// changed since the last one.
func TestNotifyDoctorEndsNothingWithNoReport(t *testing.T) {
	t.Parallel()
	srv, texts := botAPI(t, http.StatusOK)
	h := checkedHost{notifyHost(srv.URL), map[string][]string{"guests": {"lab: down"}}}
	hints := map[string]string{"disks-pool": "h", "guests": "h"}
	runVerdict(t, h, hints)
	*texts = nil
	doctorSays(h.Machine, "garbage", 1)
	for range 2 {
		if status, _, stderr := runNotify(h.Machine, "", "doctor"); status != 1 {
			t.Errorf("status = %d, stderr %q; want 1", status, stderr)
		}
	}
	runVerdict(t, h, hints)
	want := []string{"box: new: no report\nthe doctor fails:\n- no report",
		"box: ended: no report\nthe doctor fails:\n- disks-pool: h\n- guests (lab: down): h"}
	if !slices.Equal(*texts, want) {
		t.Errorf("sent %q, want %q", *texts, want)
	}
}

// A directory that no run can empty stops no message: the verdict goes, and the journal says why an
// old subject may stand.
func TestNotifyDoctorSendsWhereItCannotClear(t *testing.T) {
	t.Parallel()
	srv, texts := botAPI(t, http.StatusOK)
	m := notifyHost(srv.URL)
	m.Results["rm -rf -- "+fault.Dir] = effecttest.Result{Err: effecttest.ExitError(1)}
	doctorSays(m, failing, 1)
	status, _, stderr := runNotify(m, "", "doctor")
	if status != 0 || len(*texts) != 1 || !strings.Contains(stderr, "the last run's subjects may stand: ") {
		t.Errorf("status = %d, stderr %q, sent %q; want the verdict and the reason", status, stderr, *texts)
	}
}

// A check that a cut message lost would count as told. So every check red fits with the roles' own
// hints, each of subjectChecks with 60 long subjects, half of them new and half of the old ones
// ended. The comparison has no bound: one more subject sends again.
func TestNotifyDoctorFitsEveryCheck(t *testing.T) {
	t.Parallel()
	srv, texts := botAPI(t, http.StatusOK)
	h := checkedHost{notifyHost(srv.URL), map[string][]string{}}
	h.Files["/proc/sys/kernel/hostname"] = []byte(strings.Repeat("h", 63) + "\n")
	hints := map[string]string{}
	for name, check := range doctorChecks(t) {
		hints[name] = check.Hint
	}
	subjects := func(from, to int) {
		for _, name := range subjectChecks {
			h.wrote[name] = nil
			for i := from; i < to; i++ {
				h.wrote[name] = append(h.wrote[name], fmt.Sprintf("s%03d%s", i, strings.Repeat("x", 80)))
			}
		}
	}
	subjects(0, 60)
	runVerdict(t, h, hints)
	subjects(30, 90)
	runVerdict(t, h, hints)
	if len(*texts) != 2 {
		t.Fatalf("sent %d messages, want one a change", len(*texts))
	}
	text := (*texts)[1]
	if n := utf8.RuneCountInString(text); n >= 4000 {
		t.Errorf("the message has %d characters, want under 4000:\n%s", n, text)
	}
	for name, hint := range hints {
		if !strings.Contains(text, "\n- "+name) || !strings.Contains(text, ": "+hint) {
			t.Errorf("the message lacks %s or its hint:\n%s", name, text)
		}
	}
	subjects(30, 91)
	if runVerdict(t, h, hints); len(*texts) != 3 {
		t.Errorf("sent %d messages, want a third for one more subject", len(*texts))
	}
}

// The line of units keeps the command's standard output in its file, and passes its exit on. An
// error stays out, as its text may not leave the host.
func TestTheLineOfUnitsWritesItsSubjects(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	ws := filepath.Join(dir, "ws")
	script := "#!/bin/sh\ntest \"$*\" = 'unit active' || exit 9\necho 'ws-doctor.timer is not active'\necho 'an error' >&2\nexit 1\n"
	if err := os.WriteFile(ws, []byte(script), 0o700); err != nil { //nolint:gosec // G306: the line runs it
		t.Fatal(err)
	}
	line := strings.NewReplacer(fault.Dir, dir+"/run/doctor", hostSetup.dir(), dir, selfPath, ws).Replace(doctorChecks(t)["units"].Run)
	for word := range strings.FieldsSeq(line) {
		if at := strings.Index(word, "/"); at >= 0 && !strings.HasPrefix(word[at:], dir+"/") && word[at:] != dir {
			t.Fatalf("the line %q reaches %s, past the test's directory", line, word[at:])
		}
	}
	err := exec.CommandContext(t.Context(), "/bin/sh", "-c", line).Run() //nolint:gosec // G204: the role's own line
	if exit, ok := err.(*exec.ExitError); !ok || exit.ExitCode() != 1 {  //nolint:errorlint // Run wraps no exit
		t.Errorf("the line ends with %v, want exit 1", err)
	}
	got, err := os.ReadFile(filepath.Join(dir, "run/doctor/units")) //nolint:gosec // G304: the test's own file
	if want := "ws-doctor.timer is not active\n"; err != nil || string(got) != want {
		t.Errorf("the file holds %q, %v; want %q", got, err, want)
	}
}
