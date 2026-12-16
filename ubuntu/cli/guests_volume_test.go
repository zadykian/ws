package cli

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

func TestGuestsRemoveDeletesTheDockerVolumeAfterTheGuest(t *testing.T) {
	t.Parallel()
	m := removeMachine()
	if _, prompt, _ := removeOld(m, "no\n"); !strings.Contains(prompt, "its disk, its Docker volume, its claude volume, its history volume and its snapshots") {
		t.Errorf("prompt %q names no Docker volume", prompt)
	}
	out, _, err := removeOld(m, "yes\n")
	if err != nil || !strings.Contains(out, "deleted its Docker volume old-docker") {
		t.Fatalf("remove = %q, %v", out, err)
	}
	guest, volume := slices.Index(m.Calls, "run incus delete --force old"), slices.Index(m.Calls, "run incus storage volume delete ws old-docker")
	if guest < 0 || volume < guest {
		t.Errorf("calls %q do not delete the volume after the guest", m.Calls)
	}
}

func TestGuestsRemoveGoesOnWhereTheVolumeStays(t *testing.T) {
	t.Parallel()
	m := removeMachine()
	m.Results["incus storage volume delete ws old-docker"] = effecttest.Result{Err: errors.New("in use")}
	out, _, err := removeOld(m, "yes\n")
	if err == nil || !strings.Contains(err.Error(), "incus storage volume delete ws old-docker") {
		t.Fatalf("err = %v, want the command that deletes the volume", err)
	}
	if !strings.Contains(out, "deleted its directory") {
		t.Errorf("out %q: the directory goes on", out)
	}
}
