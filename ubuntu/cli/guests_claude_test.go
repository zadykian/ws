package cli

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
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
