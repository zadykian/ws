package cli

import (
	"os"
	"slices"
	"strings"
	"testing"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/ubuntu/values"
)

const doctorCmd = "/usr/local/bin/mise -C /opt/ws/ubuntu/host doctor project"

// doctorHost is an Ubuntu host whose mise's doctor answers line.
func doctorHost(line string, r effecttest.Result) *effecttest.Machine {
	m := effecttest.NewMachine()
	m.Files[osRelease] = []byte("ID=ubuntu\nVERSION_ID=\"26.04\"\n")
	m.Results[line] = r
	return m
}

func runDoctor(m *effecttest.Machine, euid int, args ...string) (int, string, string) {
	p := fakeProcess()
	p.Machine, p.Euid = m, euid
	return runWs(p, "", append([]string{"ubuntu", "host", "doctor"}, args...)...)
}

// The doctor passes mise's report on, and its status: 0 where each check passes.
func TestDoctorRunsMisesDoctor(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{nil, {"--json"}} {
		line := strings.Join(append([]string{doctorCmd}, args...), " ")
		m := doctorHost(line, effecttest.Result{Out: []byte("report\n")})
		status, stdout, _ := runDoctor(m, 0, args...)
		if status != 0 || stdout != "report\n" || len(m.Calls) != 2 || m.Calls[1] != "run "+line {
			t.Errorf("%q: status = %d, stdout %q, calls %q; want the report of %q", args, status, stdout, m.Calls, line)
		}
	}
}

// A failed check is mise's exit 1, which the doctor exits with, after the report and with no line
// of its own.
func TestDoctorExitsWithMisesStatus(t *testing.T) {
	t.Parallel()
	m := doctorHost(doctorCmd+" --json", effecttest.Result{Out: []byte(`{"checks":[]}`), Err: effecttest.ExitError(1)})
	status, stdout, stderr := runDoctor(m, 0, "--json")
	if status != 1 || stdout != `{"checks":[]}` || stderr != "" {
		t.Errorf("status = %d, stdout %q, stderr %q; want 1 and the report alone", status, stdout, stderr)
	}
}

func TestDoctorRefusesAnyoneButRoot(t *testing.T) {
	t.Parallel()
	m := doctorHost(doctorCmd, effecttest.Result{})
	status, _, stderr := runDoctor(m, 1000)
	if status != 1 || !strings.Contains(stderr, "run it as root") || len(m.Calls) != 0 {
		t.Errorf("status = %d, stderr %q, calls %q", status, stderr, m.Calls)
	}
}

// The host's timer runs the doctor each hour by notify doctor, as a oneshot that a failed check
// leaves clean. Its unit writes both files and starts the timer, and a second run changes nothing.
func TestDoctorTimerRunsTheDoctorHourly(t *testing.T) {
	t.Parallel()
	v, err := values.ParseHost(nil)
	if err != nil {
		t.Fatal(err)
	}
	m, u := effecttest.NewMachine(), &effecttest.Units{}
	m.Dirs["/etc/systemd/system"] = 0o755
	e := kind.Env{M: m, U: u, Out: &effecttest.Out{}, Data: v, Side: "host", Self: selfPath, ToolsFiles: hostSide("").ToolsFiles}
	units, err := kind.Load(e, enginecli.SideRoles(os.DirFS(rolesDir), "mise.host.toml"))
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(units, func(u kind.Unit) bool { return u.Name == "service/doctor" })
	if i < 0 {
		t.Fatalf("the host's units %q lack service/doctor", kind.Names(units))
	}
	s := units[i].Step
	p, err := s.Plan(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Apply(t.Context(), p); err != nil {
		t.Fatal(err)
	}
	for path, wants := range map[string][]string{
		"/etc/systemd/system/ws-doctor.service": {"\nType=oneshot\n", "\nExecCondition=/usr/bin/awk '{ exit ($$1 < 600) }' /proc/uptime\n",
			"\nExecStart=" + selfPath + " ubuntu host notify doctor\n", "\nKillMode=process\n"},
		"/etc/systemd/system/ws-doctor.timer": {"\nOnCalendar=*:30\n", "\nPersistent=false\n", "\nWantedBy=timers.target\n"},
	} {
		for _, want := range wants {
			if !strings.Contains(string(m.Files[path]), want) {
				t.Errorf("%s lacks %q:\n%s", path, want, m.Files[path])
			}
		}
	}
	for _, want := range []string{"enable ws-doctor.timer", "start ws-doctor.timer"} {
		if !slices.Contains(u.Calls, want) {
			t.Errorf("calls %q lack %q", u.Calls, want)
		}
	}
	if p, err := s.Plan(t.Context()); err != nil || len(p.Changes) != 0 {
		t.Errorf("second plan = %v, %v; want none", p.Changes, err)
	}
}

// The service's command is ws's own notify doctor, which runs the doctor.
func TestDoctorServiceRunsTheDoctor(t *testing.T) {
	t.Parallel()
	text, err := os.ReadFile(rolesDir + "/doctor/files/ws-doctor.service")
	if err != nil {
		t.Fatal(err)
	}
	_, line, _ := strings.Cut(string(text), "\nExecStart="+selfPath+" ")
	line, _, _ = strings.Cut(line, "\n")
	p := fakeProcess()
	c, rest, err := enginecli.Root(p, Command(p)).Find(strings.Fields(line))
	if err != nil || c.CommandPath() != "ws ubuntu host notify doctor" || c.ParseFlags(rest) != nil || c.Flags().NArg() != 0 {
		t.Errorf("ExecStart runs %q, which finds %q with %q left: %v", line, c.CommandPath(), rest, err)
	}
}
