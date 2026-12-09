package cli

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
)

func TestGuestsRemoveDeletesTheClaudeVolumeAfterTheGuest(t *testing.T) {
	m := removeMachine()
	out, _, err := removeOld(m, "yes\n")
	if err != nil || !strings.Contains(out, "deleted its claude volume old-claude") {
		t.Fatalf("remove = %q, %v", out, err)
	}
	guest, volume := slices.Index(m.Calls, "run incus delete --force old"), slices.Index(m.Calls, "run incus storage volume delete ws old-claude")
	if guest < 0 || volume < guest {
		t.Errorf("calls %q do not delete the claude volume after the guest", m.Calls)
	}
}

func TestGuestsRemoveSaysThatForksStillNameTheClaudeVolume(t *testing.T) {
	m := removeMachine()
	m.Results["incus storage volume delete ws old-claude"] = effecttest.Result{Err: errors.New("The storage volume is still in use")}
	out, _, err := removeOld(m, "yes\n")
	if err == nil || !strings.Contains(err.Error(), "forks of it may still name") || !strings.Contains(err.Error(), "incus storage volume delete ws old-claude") {
		t.Fatalf("err = %v, want the forks and the command that deletes the volume", err)
	}
	if !strings.Contains(out, "deleted its Docker volume old-docker") || !strings.Contains(out, "deleted its directory") {
		t.Errorf("out %q: the Docker volume and the directory go on", out)
	}
}

// A rerun after a fork held the claude volume removes the fork, then the volume, which a guest of
// the same name would take as its own. With no fork left it deletes the volume alone, and with
// neither it finds no guest.
func TestGuestsRemoveRerunDeletesTheClaudeVolumeLeft(t *testing.T) {
	m, forks := removeMachine(), oldsForks()
	forks.made = map[int][]wire.Entry{3: {{Name: "old-3", Parent: "old"}}}
	forks.fails = map[string]error{"old-3": errors.New("busy")}
	m.Results["incus storage volume delete ws old-claude"] = effecttest.Result{Err: errors.New("The storage volume is still in use")}
	if _, _, err := removeOldForks(m, &effecttest.Units{}, forks, "yes\n"); err == nil {
		t.Fatal("the first run left old-3 and old-claude with no error")
	}
	m.Results["incus list --format json"] = effecttest.Result{Out: []byte(`[]`)}
	m.Results["incus storage volume delete ws old-claude"] = effecttest.Result{}
	forks.fails = nil
	out, errs, err := removeOldForks(m, &effecttest.Units{}, forks, "yes\n")
	if err != nil || !strings.Contains(errs, "left: its claude volume old-claude, and its forks old-3, none") ||
		!strings.Contains(out, "removed the fork old-3\ndeleted its claude volume old-claude\n") {
		t.Fatalf("rerun: out %q, errs %q, err %v, want old-3 and then old-claude", out, errs, err)
	}
	first := len(m.Calls)
	out, _, err = removeOldForks(m, &effecttest.Units{}, forks, "yes\n")
	if err != nil || out != "deleted its claude volume old-claude\n" || !slices.Contains(m.Calls[first:], "run incus storage volume delete ws old-claude") {
		t.Errorf("no fork left: out %q, err %v, calls %q, want the volume deleted", out, err, m.Calls[first:])
	}
	lists := 0
	for _, c := range m.Calls[first:] {
		if strings.Contains(c, "storage volume list") {
			lists++
		}
	}
	if lists != 1 {
		t.Errorf("no fork left: the pool's volumes are listed %d times, want once", lists)
	}
	m.Results["incus storage volume list ws type=custom --format csv --columns n"] = effecttest.Result{Out: []byte("old-docker\n")}
	if _, _, err := removeOldForks(m, &effecttest.Units{}, forks, "yes\n"); err == nil || !strings.Contains(err.Error(), "no guest of ws's named old") {
		t.Errorf("nothing left: err %v, want no guest", err)
	}
}
