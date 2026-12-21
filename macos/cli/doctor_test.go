package cli

import (
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

const macDoctorCmd = "/usr/local/bin/mise -C /opt/ws/macos doctor project"

// doctorMac is a Mac on arm64 whose mise's doctor answers line.
func doctorMac(line string, r effecttest.Result) *effecttest.Machine {
	m := effecttest.NewMachine()
	m.Results["uname -sm"] = effecttest.Result{Out: []byte("Darwin arm64\n")}
	m.Results[line] = r
	return m
}

func runMacDoctor(m *effecttest.Machine, euid int, args ...string) (status int, stdout, stderr string) {
	p := fakeProcess()
	p.Machine, p.Euid = m, euid
	return runWs(p, append([]string{"macos", "doctor"}, args...)...)
}

// The doctor runs mise's doctor as the user, and passes its report on with its status: 0 where each
// check passes.
func TestMacDoctorRunsMisesDoctor(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{nil, {"--json"}} {
		line := strings.Join(append([]string{macDoctorCmd}, args...), " ")
		m := doctorMac(line, effecttest.Result{Out: []byte("report\n")})
		status, stdout, _ := runMacDoctor(m, 501, args...)
		if status != 0 || stdout != "report\n" || len(m.Calls) != 2 || m.Calls[1] != "run "+line {
			t.Errorf("%q: status = %d, stdout %q, calls %q; want the report of %q", args, status, stdout, m.Calls, line)
		}
	}
}

// A failed check is mise's exit 1, which the doctor exits with, after the report and with no line
// of its own.
func TestMacDoctorExitsWithMisesStatus(t *testing.T) {
	t.Parallel()
	m := doctorMac(macDoctorCmd+" --json", effecttest.Result{Out: []byte(`{"checks":[]}`), Err: effecttest.ExitError(1)})
	status, stdout, stderr := runMacDoctor(m, 501, "--json")
	if status != 1 || stdout != `{"checks":[]}` || stderr != "" {
		t.Errorf("status = %d, stdout %q, stderr %q; want 1 and the report alone", status, stdout, stderr)
	}
}

func TestMacDoctorRefuses(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, uname string
		euid        int
		args        []string
		want        string
	}{
		{"root", "Darwin arm64", 0, nil, "ws macos doctor: run it as yourself, not root"},
		{"a server", "Darwin arm64", 501, []string{"--server", "srv"}, "ws macos doctor: doctor takes no --server"},
		{"Linux", "Linux x86_64", 501, nil, `not "Linux x86_64"`},
	} {
		m := doctorMac(macDoctorCmd, effecttest.Result{})
		m.Results["uname -sm"] = effecttest.Result{Out: []byte(c.uname + "\n")}
		status, _, stderr := runMacDoctor(m, c.euid, c.args...)
		if status != 1 || !strings.Contains(stderr, c.want) || strings.Contains(strings.Join(m.Calls, "\n"), "mise") {
			t.Errorf("%s: status = %d, stderr %q, calls %q; want 1 and %q, with no run of mise", c.name, status, stderr, m.Calls, c.want)
		}
	}
}
