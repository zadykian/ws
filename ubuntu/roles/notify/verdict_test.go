package notify_test

import (
	"slices"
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
	}{
		{"a fail and a timeout", report, 1, []notify.Fault{
			{Name: "failed", Hint: "systemctl list-units --state=failed lists them"},
			{Name: "tailnet", Hint: "ws ubuntu host tailscale check"},
		}},
		{"a pass", `{"errors":[],"checks":[{"name":"services","status":"pass"}]}`, 0, nil},
		{"mise's error", `{"errors":["unknown depends x"],"checks":[]}`, 1, []notify.Fault{{Name: "mise", Hint: "unknown depends x"}}},
		{"garbage", "mise: not found", 1, []notify.Fault{{Name: notify.NoReport}}},
		{"nothing", "", 0, []notify.Fault{{Name: notify.NoReport}}},
		{"an empty object", "{}", 0, []notify.Fault{{Name: notify.NoReport}}},
		{"an exit with no fault", `{"errors":[],"checks":[]}`, 1, []notify.Fault{{Name: notify.NoReport}}},
	} {
		if got := notify.Verdict([]byte(c.report), c.code); !slices.Equal(got, c.want) {
			t.Errorf("%s: Verdict = %+v, want %+v", c.name, got, c.want)
		}
	}
}

func TestMessageNamesEachFault(t *testing.T) {
	t.Parallel()
	got := notify.Message([]notify.Fault{{Name: "failed", Hint: "h"}, {Name: notify.NoReport}})
	if want := "the doctor fails:\n- failed: h\n- no report"; got != want {
		t.Errorf("Message = %q, want %q", got, want)
	}
	if got := notify.Message(nil); got != "the doctor passes again" {
		t.Errorf("Message of a pass = %q", got)
	}
}

// The state compares names alone. A missing state is a pass, and Keep makes its directories.
func TestKeepAndChanged(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	fail := []notify.Fault{{Name: "failed", Hint: "h"}, {Name: notify.NoReport}}
	for _, c := range []struct {
		name   string
		faults []notify.Fault
		want   bool
	}{
		{"a pass with no state", nil, false},
		{"a fail with no state", fail, true},
	} {
		if got, err := notify.Changed(m, c.faults); err != nil || got != c.want {
			t.Errorf("%s: Changed = %v, %v; want %v", c.name, got, err, c.want)
		}
	}
	if err := notify.Keep(m, fail); err != nil {
		t.Fatal(err)
	}
	if got := string(m.Files[notify.StateFile]); got != "failed\nno report\n" || m.Dirs["/var/lib/ws/notify"] == 0 {
		t.Errorf("the state is %q, dirs %v", got, m.Dirs)
	}
	for _, c := range []struct {
		name   string
		faults []notify.Fault
		want   bool
	}{
		{"the same", fail, false},
		{"a new hint alone", []notify.Fault{{Name: "failed", Hint: "other"}, {Name: notify.NoReport}}, false},
		{"one cleared", fail[:1], true},
		{"a pass", nil, true},
	} {
		if got, err := notify.Changed(m, c.faults); err != nil || got != c.want {
			t.Errorf("%s: Changed = %v, %v; want %v", c.name, got, err, c.want)
		}
	}
}
