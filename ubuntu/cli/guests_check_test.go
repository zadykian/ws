package cli

import (
	"errors"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// The check reads each guest of the list, prints its problems and exits 1. A list of none passes.
func TestGuestsCheckPrintsEachProblem(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Files[hostVars] = []byte(guestsFile)
	m.Results["incus list --columns ns --format json"] = effecttest.Result{Out: []byte(`[{"name":"lab","status":"Stopped","profiles":["ws"]}]`)}
	p := fakeProcess()
	p.Machine, p.Euid = m, 0
	status, stdout, stderr := runWs(p, "", "ubuntu", "host", "guests", "check")
	if status != 1 || stdout != "the guest lab is Stopped, not Running\n" || stderr != "" {
		t.Errorf("status %d, stdout %q, stderr %q; want the stopped guest alone", status, stdout, stderr)
	}
	m.Files[hostVars] = []byte("WS_SLOT: 9\nWS_INCUS_GUESTS: []\n")
	if status, stdout, _ := runWs(p, "", "ubuntu", "host", "guests", "check"); status != 0 || stdout != "guests: the list's 0 pass each read\n" {
		t.Errorf("status %d, stdout %q; want a pass", status, stdout)
	}
}

// A fault whose text changed gives the same subject, so the bot sends nothing again. A person who is
// not root reads the problems, and the check writes no file.
func TestGuestsCheckGivesAnotherTextTheSameSubject(t *testing.T) {
	t.Parallel()
	var texts []string
	for _, c := range []struct {
		euid     int
		err      error
		subjects string
	}{
		{0, errors.New("dial: timed out"), "lab: no answer\n"}, {0, errors.New("EOF"), "lab: no answer\n"}, {1000, errors.New("denied"), ""},
	} {
		m := effecttest.NewMachine()
		m.Files[hostVars] = []byte(guestsFile)
		m.Results["incus list --columns ns --format json"] = effecttest.Result{Out: []byte(`[{"name":"lab","status":"Running"}]`)}
		m.Results["incus exec lab -- sh -c true sh"] = effecttest.Result{Err: c.err}
		p := fakeProcess()
		p.Machine, p.Euid = m, c.euid
		status, stdout, _ := runWs(p, "", "ubuntu", "host", "guests", "check")
		if got := string(m.Files["/run/ws/doctor/guests"]); status != 1 || got != c.subjects {
			t.Errorf("as %d: status %d, subjects %q; want 1 and %q", c.euid, status, got, c.subjects)
		}
		texts = append(texts, stdout)
	}
	if texts[0] == texts[1] || texts[2] == "" {
		t.Errorf("the lines are %q, want another for each error", texts)
	}
}
