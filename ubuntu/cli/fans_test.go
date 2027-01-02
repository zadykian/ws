package cli

import (
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/ubuntu/values"
)

// runFansCheck runs the command of the doctor's check fans on m.
func runFansCheck(m *effecttest.Machine) (int, string, string) {
	p := fakeProcess()
	p.Machine = m
	return runWs(p, "", "ubuntu", "host", "fans", "check")
}

// The check passes with the note where the role's units are off, for the reason that a setup's run
// gives. No fans.json stands there, as the unit writes none.
func TestFansCheckIsOffWhereTheUnitsAre(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct{ maker, values string }{
		"another board":   {"QEMU", ""},
		"no DMI file":     {"", ""},
		"no vendor named": {fansBoard, "WS_FANS_BOARD_VENDOR: \"\"\n"},
	} {
		m, out := effecttest.NewMachine(), &effecttest.Out{}
		if tc.maker != "" {
			withBoard(m, tc.maker)
		}
		if tc.values != "" {
			m.Files[hostVars] = []byte(tc.values)
		}
		v, err := values.ReadHost(m, hostVars)
		if err != nil {
			t.Fatal(err)
		}
		if got, err := planned(t, loadHost(t, kind.Env{M: m, Out: out}, v), "service/fans"); err != nil || got != nil || len(out.Lines) != 1 {
			t.Fatalf("%s: the unit plans %q, %v, and says %q; want it off", name, got, err, out.Lines)
		}
		want := strings.Replace(out.Lines[0], "say: service/fans", "fans", 1) + "\n"
		if status, stdout, stderr := runFansCheck(m); status != 0 || stdout != want || stderr != "" {
			t.Errorf("%s: status %d, stdout %q, stderr %q; want 0 and %q", name, status, stdout, stderr, want)
		}
	}
}

func TestFansCheckReadsTheBoardOfTheConfig(t *testing.T) {
	t.Parallel()
	m := fansMachine()
	if status, _, stderr := runFansCheck(m); status != 1 || !strings.Contains(stderr, fansConfig) || !strings.Contains(stderr, "run ws ubuntu host setup") {
		t.Errorf("no config: status %d, stderr %q; want 1, %s and the setup that writes it", status, stderr, fansConfig)
	}
	m.Files[fansConfig] = []byte(`{"interval": 0}`)
	if status, _, stderr := runFansCheck(m); status != 1 || !strings.Contains(stderr, fansConfig+": interval") {
		t.Errorf("a refused config: status %d, stderr %q; want 1 and the interval of %s", status, stderr, fansConfig)
	}
	m.Files[fansConfig] = []byte(`{"interval": 1, "step": {"up": 1, "down": 1},
		"controls": [{"name": "Pump", "hwmon": "nct6687", "label": "Pump Fan", "percent": 50}]}`)
	want := "the module nct6687 is not loaded, so the board's own curves drive its fans\n"
	if status, stdout, stderr := runFansCheck(m); status != 1 || stdout != want || stderr != "" {
		t.Errorf("no module: status %d, stdout %q, stderr %q; want 1 and %q", status, stdout, stderr, want)
	}
	const device = "/sys/class/hwmon/hwmon3"
	m.Dirs["/sys/module/nct6687"], m.Dirs["/sys/class/hwmon"], m.Dirs[device] = 0o755, 0o755, 0o755
	m.Files[device+"/name"], m.Files[device+"/fan1_label"], m.Files[device+"/pwm1"] = []byte("nct6687\n"), []byte("Pump Fan\n"), []byte("128\n")
	want = "fans: the board's driver is loaded, and each header and hwmon sensor reads\n"
	if status, stdout, stderr := runFansCheck(m); status != 0 || stdout != want || stderr != "" {
		t.Errorf("the board: status %d, stdout %q, stderr %q; want 0 and %q", status, stdout, stderr, want)
	}
}
