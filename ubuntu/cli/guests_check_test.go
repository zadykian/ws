package cli

import (
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// The check reads each guest of the list, prints its problems and exits 1. A list of none passes.
func TestGuestsCheckPrintsEachProblem(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Files[hostVars] = []byte(guestsFile)
	m.Results["incus list --format json"] = effecttest.Result{Out: []byte(`[{"name":"lab","status":"Stopped","profiles":["ws"]}]`)}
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
