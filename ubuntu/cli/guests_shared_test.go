package cli

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
	"github.com/zadykian/ws/ubuntu/roles/incus"
)

// sharedVolumes are old's volumes that its forks mount, by what the removal calls each.
var sharedVolumes = []struct{ what, vol string }{{"claude volume", "old-claude"}, {"history volume", "old-history"}}

func TestGuestsRemoveDeletesTheSharedVolumesAfterTheGuest(t *testing.T) {
	t.Parallel()
	m := removeMachine()
	out, _, err := removeOld(m, "yes\n")
	if err != nil {
		t.Fatalf("remove = %q, %v", out, err)
	}
	guest := slices.Index(m.Calls, "run incus delete --force old")
	for _, v := range sharedVolumes {
		if !strings.Contains(out, "deleted its "+v.what+" "+v.vol) {
			t.Errorf("out %q names no deleted %s", out, v.vol)
		}
		if volume := slices.Index(m.Calls, "run incus storage volume delete ws "+v.vol); guest < 0 || volume < guest {
			t.Errorf("calls %q do not delete %s after the guest", m.Calls, v.vol)
		}
	}
}

// Where Incus still uses one shared volume, the other goes, and the error names the one left.
func TestGuestsRemoveNamesTheSharedVolumeLeft(t *testing.T) {
	t.Parallel()
	for i, v := range sharedVolumes {
		m := removeMachine()
		m.Results["incus storage volume delete ws "+v.vol] = effecttest.Result{Err: errors.New("The storage volume is still in use")}
		out, _, err := removeOld(m, "yes\n")
		if err == nil || !strings.Contains(err.Error(), "its "+v.what+" "+v.vol+": ") ||
			!strings.Contains(err.Error(), "Run ws ubuntu host guests remove old again") {
			t.Fatalf("%s: err = %v, want the volume and the rerun", v.vol, err)
		}
		other := sharedVolumes[1-i]
		if !strings.Contains(out, "deleted its "+other.what+" "+other.vol) || !strings.Contains(out, "deleted its Docker volume old-docker") ||
			!strings.Contains(out, "deleted its directory") {
			t.Errorf("%s: out %q: the other volumes and the directory go on", v.vol, out)
		}
	}
}

// A rerun after a fork held the shared volumes removes the fork, then the volumes, which a guest
// of the same name would take as its own. With no fork left it deletes the volumes alone, and with
// neither it finds no guest.
func TestGuestsRemoveRerunDeletesTheVolumesLeft(t *testing.T) {
	t.Parallel()
	m, forks := removeMachine(), oldsForks()
	forks.made = map[int][]wire.Entry{3: {{Name: "old-3", Parent: "old"}}}
	forks.fails = map[string]error{"old-3": errors.New("busy")}
	if _, _, err := removeOldForks(m, &effecttest.Units{}, forks, "yes\n"); err == nil {
		t.Fatal("the first run left old-3 and the shared volumes with no error")
	}
	forks.fails = nil
	guestGone(m, "old-claude", "old-history")
	deleted := "deleted its claude volume old-claude\ndeleted its history volume old-history\n"
	out, errs, err := removeOldForks(m, &effecttest.Units{}, forks, "yes\n")
	if err != nil || !strings.Contains(errs, "left: its claude volume old-claude, its history volume old-history, and its forks old-3, none") ||
		out != "removed the fork old-3\n"+deleted {
		t.Fatalf("rerun: out %q, errs %q, err %v, want old-3 and then both volumes", out, errs, err)
	}
	first := len(m.Calls)
	out, _, err = removeOldForks(m, &effecttest.Units{}, forks, "yes\n")
	if err != nil || out != deleted {
		t.Errorf("no fork left: out %q, err %v, want both volumes deleted", out, err)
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
	guestGone(m, "old-docker", "old-history")
	first = len(m.Calls)
	out, errs, err = removeOldForks(m, &effecttest.Units{}, forks, "yes\n")
	if err != nil || !strings.Contains(errs, "left: its Docker volume old-docker, and its history volume old-history?") ||
		out != "deleted its Docker volume old-docker\ndeleted its history volume old-history\n" ||
		slices.Contains(m.Calls[first:], "run incus storage volume delete ws old-claude") {
		t.Errorf("no claude volume left: out %q, errs %q, err %v, calls %q", out, errs, err, m.Calls[first:])
	}
	guestGone(m, "old-docker")
	out, errs, err = removeOldForks(m, &effecttest.Units{}, forks, "yes\n")
	if err != nil || !strings.Contains(errs, "left: its Docker volume old-docker?") || out != "deleted its Docker volume old-docker\n" {
		t.Errorf("the Docker volume alone left: out %q, errs %q, err %v, want it asked for and deleted", out, errs, err)
	}
	guestGone(m)
	if _, _, err := removeOldForks(m, &effecttest.Units{}, forks, "yes\n"); err == nil || !strings.Contains(err.Error(), "no guest of ws's named old") {
		t.Errorf("nothing left: err %v, want no guest", err)
	}
}

// guestGone leaves m as a run does that deleted the guest old, its sockets and its directory, and
// kept the volumes vols.
func guestGone(m *effecttest.Machine, vols ...string) {
	m.Results["incus list --format json"] = effecttest.Result{Out: []byte(`[]`)}
	m.Results["incus storage volume list ws type=custom --format csv --columns n"] = effecttest.Result{Out: []byte(strings.Join(vols, "\n"))}
	delete(m.Dirs, "/run/ws/guests/old")
	for _, socket := range oldSockets {
		delete(m.Links, wantsDir+"/"+socket)
	}
}

// The sockets and the directory hold no data, so a rerun that finds them alone asks nothing.
func TestGuestsRemoveRerunAsksNothingForASocketOrTheDirectory(t *testing.T) {
	t.Parallel()
	for want, leave := range map[string]func(*effecttest.Machine){
		"stopped and disabled its git proxy's socket ws-git-proxy@old.socket\n": func(m *effecttest.Machine) {
			m.Links[wantsDir+"/ws-git-proxy@old.socket"] = "/etc/systemd/system/ws-git-proxy@.socket"
		},
		"deleted its directory /run/ws/guests/old and its line of " + incus.DirsConf + "\n": func(m *effecttest.Machine) {
			m.Dirs["/run/ws/guests/old"] = 0o710
		},
	} {
		m := removeMachine()
		guestGone(m)
		leave(m)
		if out, errs, err := removeOld(m, ""); err != nil || errs != "" || out != want {
			t.Errorf("out %q, errs %q, err %v; want %q and no question", out, errs, err, want)
		}
	}
}
