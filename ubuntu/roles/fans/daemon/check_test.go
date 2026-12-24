package daemon

import (
	"io/fs"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// boardConfig is a config of a CPU's sensor, a GPU's and their average, and of two of the board's
// headers.
const boardConfig = `{"interval": 1, "step": {"up": 10, "down": 10},
	"sensors": [{"name": "cpu", "hwmon": "coretemp", "label": "Package id 0"}, {"name": "gpu", "nvidia": 0},
		{"name": "cpu_average", "average": "cpu", "seconds": 60}, {"name": "highest", "max": ["cpu", "gpu"]}],
	"curves": [{"name": "cpu", "sensor": "cpu_average", "points": [[50, 30]]}],
	"controls": [{"name": "Pump", "hwmon": "nct6687", "label": "Pump Fan", "curve": "cpu"},
		{"name": "Case", "hwmon": "nct6687", "label": "System Fan #1", "percent": 0}]}`

// board is a machine with each channel of boardConfig, and the board's driver loaded.
func board() *effecttest.Machine {
	m := effecttest.NewMachine()
	for _, d := range []string{"/sys/module/nct6687", hwmonRoot, hwmonRoot + "/hwmon0", hwmonRoot + "/hwmon1"} {
		m.Dirs[d] = 0o755
	}
	for name, text := range map[string]string{
		"hwmon0/name": "coretemp", "hwmon0/temp1_label": "Package id 0", "hwmon0/temp1_input": "45500",
		"hwmon1/name": "nct6687", "hwmon1/fan2_label": "Pump Fan", "hwmon1/pwm2": "128",
		"hwmon1/fan3_label": "System Fan #1", "hwmon1/pwm3": "0",
	} {
		m.Files[hwmonRoot+"/"+name] = []byte(text + "\n")
	}
	return m
}

func TestUnreadableNamesEachChannelThatDoesNotRead(t *testing.T) {
	t.Parallel()
	cfg, err := Parse([]byte(boardConfig))
	if err != nil {
		t.Fatal(err)
	}
	const unloaded = "the module nct6687 is not loaded, so the board's own curves drive its fans"
	gone := func(paths ...string) func(*effecttest.Machine) {
		return func(m *effecttest.Machine) {
			for _, p := range paths {
				delete(m.Files, p)
				delete(m.Dirs, p)
			}
		}
	}
	for _, tc := range []struct {
		name   string
		change func(*effecttest.Machine)
		want   []string
	}{
		{"each reads", func(*effecttest.Machine) {}, nil},
		{"no module, whose headers are gone too", gone("/sys/module/nct6687", hwmonRoot+"/hwmon1"), []string{unloaded}},
		{"no module and no CPU's sensor", gone("/sys/module/nct6687", hwmonRoot+"/hwmon1", hwmonRoot+"/hwmon0/temp1_label"),
			[]string{unloaded, "sensor cpu: no temp labelled Package id 0 on a hwmon device coretemp"}},
		{"a header gone", gone(hwmonRoot + "/hwmon1/fan3_label"),
			[]string{"fan Case: no fan labelled System Fan #1 on a hwmon device nct6687"}},
		{"a header with no speed", gone(hwmonRoot + "/hwmon1/pwm2"),
			[]string{"fan Pump: cannot read /sys/class/hwmon/hwmon1/pwm2: file does not exist"}},
		{"a sensor that gives no number", func(m *effecttest.Machine) { m.Files[hwmonRoot+"/hwmon0/temp1_input"] = []byte("x\n") },
			[]string{`sensor cpu: /sys/class/hwmon/hwmon0/temp1_input holds "x", not a number`}},
		{"no hwmon at all", gone(hwmonRoot), []string{
			"sensor cpu: no temp labelled Package id 0 on a hwmon device coretemp",
			"fan Pump: no fan labelled Pump Fan on a hwmon device nct6687",
			"fan Case: no fan labelled System Fan #1 on a hwmon device nct6687"}},
	} {
		m := board()
		tc.change(m)
		if got, err := Unreadable(m, cfg); err != nil || !slices.Equal(got, tc.want) {
			t.Errorf("%s: Unreadable = %q, %v; want %q", tc.name, got, err, tc.want)
		}
		if i := slices.IndexFunc(m.Calls, func(c string) bool {
			return !strings.HasPrefix(c, "read") && !strings.HasPrefix(c, "stat ")
		}); i >= 0 {
			t.Errorf("%s: the check ran %q, want reads alone", tc.name, m.Calls[i])
		}
	}
}

// sealed is a machine that refuses a look at the module.
type sealed struct{ *effecttest.Machine }

func (sealed) Stat(path string) (effect.Info, error) {
	return effect.Info{}, &fs.PathError{Op: "stat", Path: path, Err: fs.ErrPermission}
}

func TestUnreadableFailsWhereTheModuleCannotBeLookedUp(t *testing.T) {
	t.Parallel()
	if got, err := Unreadable(sealed{board()}, Config{}); err == nil || got != nil {
		t.Errorf("Unreadable = %q, %v; want the look's error alone", got, err)
	}
}
