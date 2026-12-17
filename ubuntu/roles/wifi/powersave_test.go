package wifi

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/resource"
)

const net = "/sys/class/net"

// links is a machine whose wireless links print their power save as saves gives it, beside a
// wired link.
func links(saves map[string]string) *effecttest.Machine {
	m := effecttest.NewMachine()
	m.After = map[string]map[string]effecttest.Result{}
	m.Dirs[net] = 0o755
	m.Dirs[net+"/enp5s0"] = 0o755
	for link, save := range saves {
		m.Dirs[net+"/"+link] = 0o755
		m.Dirs[net+"/"+link+"/wireless"] = 0o755
		m.Results[get(link)] = effecttest.Result{Out: []byte(save + "\n")}
		m.Results[set(link)] = effecttest.Result{}
		m.After[set(link)] = map[string]effecttest.Result{get(link): {Out: []byte(saveOff + "\n")}}
	}
	return m
}

func get(link string) string { return "iw dev " + link + " get power_save" }
func set(link string) string { return "iw dev " + link + " set power_save off" }

func headlines(cs []resource.Change) []string {
	var got []string
	for _, c := range cs {
		got = append(got, c.String())
	}
	return got
}

func TestPowerSaveOnIsTurnedOffAndASecondPlanIsEmpty(t *testing.T) {
	t.Parallel()
	m := links(map[string]string{"wlp4s0": saveOn, "wlx0a": saveOff})
	changes, err := PowerSave(m).Plan(t.Context())
	if want := []string{"turn power save off on wlp4s0"}; err != nil || !slices.Equal(headlines(changes), want) {
		t.Fatalf("changes = %q, err = %v; want %q", headlines(changes), err, want)
	}
	if err := changes[0].Apply(t.Context()); err != nil || !slices.Contains(m.Calls, "root "+set("wlp4s0")) {
		t.Fatalf("apply = %v, calls %q", err, m.Calls)
	}
	if again, err := PowerSave(m).Plan(t.Context()); err != nil || len(again) != 0 {
		t.Errorf("a second plan = %q, %v; want none", headlines(again), err)
	}
	if slices.ContainsFunc(m.Calls, func(c string) bool { return strings.Contains(c, "enp5s0 ") }) {
		t.Errorf("calls %q; want none on the wired link", m.Calls)
	}
}

func TestPowerSaveWithNoWirelessLinkPlansNothing(t *testing.T) {
	t.Parallel()
	for name, m := range map[string]*effecttest.Machine{"wired": links(nil), "no sysfs": effecttest.NewMachine()} {
		if changes, err := PowerSave(m).Plan(t.Context()); err != nil || len(changes) != 0 {
			t.Errorf("%s: changes = %q, err = %v; want none", name, headlines(changes), err)
		}
	}
}

func TestPowerSaveFailsOnWhatIwCannotRead(t *testing.T) {
	t.Parallel()
	m := links(map[string]string{"wlp4s0": "Power save: maybe"})
	if _, err := PowerSave(m).Plan(t.Context()); err == nil || !strings.Contains(err.Error(), `iw prints "Power save: maybe" for the power save of wlp4s0`) {
		t.Errorf("err = %v; want iw's text named", err)
	}
	m.Results[get("wlp4s0")] = effecttest.Result{Err: errors.New("command failed: Operation not supported (-95)")}
	if _, err := PowerSave(m).Plan(t.Context()); err == nil || !strings.Contains(err.Error(), "iw reads no power save of wlp4s0: command failed") {
		t.Errorf("err = %v; want iw's failure named", err)
	}
}

func TestPowerSaveSaysWhereIwSetsNone(t *testing.T) {
	t.Parallel()
	m := links(map[string]string{"wlp4s0": saveOn})
	m.Results[set("wlp4s0")] = effecttest.Result{Err: errors.New("command failed: Device or resource busy (-16)")}
	changes, err := PowerSave(m).Plan(t.Context())
	if err != nil || len(changes) != 1 {
		t.Fatalf("changes = %q, err = %v", headlines(changes), err)
	}
	if err := changes[0].Apply(t.Context()); err == nil || !strings.Contains(err.Error(), "iw sets no power save on wlp4s0") {
		t.Errorf("apply = %v; want iw's failure named", err)
	}
}
