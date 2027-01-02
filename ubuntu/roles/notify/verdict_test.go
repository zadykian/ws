package notify_test

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/roles/notify"
)

// report is mise's doctor's JSON, as the pinned mise printed it in a trial.
const report = `{"errors":[],"checks":[
{"name":"failed","description":"d","source":"s","status":"fail","message":"m","hint":"systemctl list-units --state=failed lists them"},
{"name":"guests","description":"d","source":"s","status":"blocked","message":"m","hint":"h"},
{"name":"reboot","description":"d","source":"s","status":"skipped","message":"m","hint":"h"},
{"name":"services","description":"d","source":"s","status":"pass","message":"m","hint":"h"},
{"name":"tailnet","description":"d","source":"s","status":"error","message":"timed out after 1s","hint":"ws ubuntu host tailscale check"}]}`

func TestVerdictListsTheFaults(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, report string
		code         int
		want         []notify.Fault
		checked      bool
	}{
		{"a fail and a timeout", report, 1, []notify.Fault{
			{Name: "failed", Hint: "systemctl list-units --state=failed lists them"},
			{Name: "tailnet", Hint: "ws ubuntu host tailscale check"},
		}, true},
		{"a pass", `{"errors":[],"checks":[{"name":"services","status":"pass"}]}`, 0, nil, true},
		{"mise's error beside a check", `{"errors":["e"],"checks":[{"name":"services","status":"pass"}]}`, 1, []notify.Fault{{Name: "mise", Hint: "e"}}, true},
		{"mise's error", `{"errors":["unknown depends x"],"checks":[]}`, 1, []notify.Fault{{Name: "mise", Hint: "unknown depends x"}}, false},
		{"garbage", "mise: not found", 1, []notify.Fault{{Name: notify.NoReport}}, false},
		{"nothing", "", 0, []notify.Fault{{Name: notify.NoReport}}, false},
		{"no check", `{"errors":[],"checks":[]}`, 0, []notify.Fault{{Name: notify.NoReport}}, false},
		{"an exit with no fault", `{"errors":[],"checks":[{"name":"services","status":"pass"}]}`, 1, []notify.Fault{{Name: notify.NoReport}}, false},
	} {
		if got, checked := notify.Verdict([]byte(c.report), c.code); !reflect.DeepEqual(got, c.want) || checked != c.checked {
			t.Errorf("%s: Verdict = %+v, %v; want %+v, %v", c.name, got, checked, c.want, c.checked)
		}
	}
}

// The first fail, and one after a pass, hold no line of the change, as all is new.
func TestMessageNamesEachFault(t *testing.T) {
	t.Parallel()
	lab := notify.Pair{Name: "guests", Subject: "lab: down"}
	docker := notify.Pair{Name: "guests", Subject: "main: docker.service failed"}
	guests := notify.Fault{Name: "guests", Hint: "h", Subjects: []string{docker.Subject, lab.Subject}}
	failed := notify.Fault{Name: "failed", Hint: "h"}
	long := strings.Repeat("a", 64)
	for _, c := range []struct {
		name   string
		faults []notify.Fault
		change notify.Change
		want   string
	}{
		{"a pass", nil, notify.Change{Ended: []notify.Pair{lab}}, "the doctor passes again"},
		{"a first fail", []notify.Fault{failed, guests, {Name: notify.NoReport}},
			notify.Change{New: []notify.Pair{{Name: "failed"}, lab, docker, {Name: notify.NoReport}}},
			"the doctor fails:\n- failed: h\n- guests (main: docker.service failed; lab: down): h\n- no report"},
		{"a second fault", []notify.Fault{guests}, notify.Change{New: []notify.Pair{lab}, Stand: []notify.Pair{lab, docker}},
			"new: guests (lab: down)\nthe doctor fails:\n- guests (main: docker.service failed; lab: down): h"},
		{"no report under a standing fault", []notify.Fault{{Name: notify.NoReport}},
			notify.Change{New: []notify.Pair{{Name: notify.NoReport}}, Stand: []notify.Pair{lab, {Name: notify.NoReport}}},
			"new: no report\nthe doctor fails:\n- no report"},
		{"one fault in another's place", []notify.Fault{failed}, notify.Change{New: []notify.Pair{{Name: "failed"}}, Ended: []notify.Pair{lab, docker}},
			"new: failed\nended: guests (lab: down), guests (main: docker.service failed)\nthe doctor fails:\n- failed: h"},
		{"over the bounds", []notify.Fault{{Name: "x", Subjects: []string{long, long + "a", "c", "d", "e"}}},
			notify.Change{Ended: []notify.Pair{{Name: "x", Subject: long + "b"}, lab, lab, lab}},
			"ended: x (" + long[:63] + "…), guests (lab: down), guests (lab: down) and 1 more\nthe doctor fails:\n" +
				"- x (" + long + "; " + long[:63] + "…; c and 2 more)"},
	} {
		if got := notify.Message(c.faults, c.change); got != c.want {
			t.Errorf("%s: Message = %q, want %q", c.name, got, c.want)
		}
	}
}

// The state compares each pair of name and subject. A missing state is a pass, and Keep makes its
// directories.
func TestKeepAndChanged(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	guests := func(subjects ...string) notify.Fault { return notify.Fault{Name: "guests", Subjects: subjects} }
	pair := func(subject string) notify.Pair { return notify.Pair{Name: "guests", Subject: subject} }
	bare := notify.Fault{Name: "units"}
	fail := []notify.Fault{guests("main: down", "lab: down"), bare}
	check := func(name string, faults []notify.Fault, want notify.Change) {
		t.Helper()
		got, err := notify.Changed(m, faults, true)
		if err != nil || !slices.Equal(got.New, want.New) || !slices.Equal(got.Ended, want.Ended) {
			t.Errorf("%s: Changed = %+v, %v; want %+v", name, got, err, want)
		}
		if got.None() != (len(want.New)+len(want.Ended) == 0) {
			t.Errorf("%s: None = %v of %+v", name, got.None(), got)
		}
	}
	all := []notify.Pair{pair("lab: down"), pair("main: down"), {Name: "units"}}
	check("a pass with no state", nil, notify.Change{})
	check("a fail with no state", fail, notify.Change{New: all})
	if err := notify.Keep(m, all); err != nil {
		t.Fatal(err)
	}
	if got, want := string(m.Files[notify.StateFile]), "guests (lab: down)\nguests (main: down)\nunits\n"; got != want || m.Dirs["/var/lib/ws/notify"] == 0 {
		t.Errorf("the state is %q, want %q; dirs %v", got, want, m.Dirs)
	}
	check("the same in another order", []notify.Fault{bare, guests("lab: down", "main: down")}, notify.Change{})
	check("a new hint alone", []notify.Fault{{Name: "guests", Hint: "h", Subjects: fail[0].Subjects}, bare}, notify.Change{})
	check("one subject cleared", []notify.Fault{guests("main: down"), bare}, notify.Change{Ended: all[:1]})
	check("no subject left", []notify.Fault{guests(), bare}, notify.Change{New: []notify.Pair{pair("")}, Ended: all[:2]})
	check("a pass", nil, notify.Change{Ended: all})
}

// A run in which no check ran ends no fault of a check, as it read none. An error of the run before
// ends, as that is mise's own.
func TestChangedKeepsWhatNoCheckRead(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Files[notify.StateFile] = []byte("disks-pool\nguests (lab: down)\nmise\n")
	got, err := notify.Changed(m, []notify.Fault{{Name: notify.NoReport}}, false)
	want := notify.Change{New: []notify.Pair{{Name: notify.NoReport}}, Ended: []notify.Pair{{Name: "mise"}},
		Stand: []notify.Pair{{Name: "disks-pool"}, {Name: "guests", Subject: "lab: down"}, {Name: notify.NoReport}}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("Changed = %+v, %v; want %+v", got, err, want)
	}
}
