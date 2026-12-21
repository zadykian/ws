package guestremoval

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
	"github.com/zadykian/ws/ubuntu/roles/incus"
)

const wantsDir = "/etc/systemd/system/sockets.target.wants"

var errStuck = errors.New("busy")

// host is a host of the guest old, whose every act changes what is left. The one act stuck fails,
// with no effect: a command's line, a file's write, a unit's stop or disable, or a fork's check or
// removal. "list 2" is the second list of the forks. "the delete's end" fails once the guest is gone.
type host struct {
	*effecttest.Machine
	units   *effecttest.Units
	stuck   string
	guest   bool
	volumes []string
	forks   []string
	// late are the forks that the guest makes just before its end.
	late    []string
	reloads int
	lists   int
}

func newHost() *host {
	h := &host{Machine: effecttest.NewMachine(), units: &effecttest.Units{}, guest: true, forks: []string{"old-1"},
		volumes: []string{"lab-docker", "old-docker", "old-claude", "old-history"}}
	h.Dirs[wantsDir], h.Dirs["/run/ws/guests/lab"], h.Dirs["/run/ws/guests/old"] = 0o755, 0o710, 0o710
	h.Files[incus.DirsConf] = []byte("d /run/ws/guests/lab 0710 0 900001 -\nd /run/ws/guests/old 0710 0 900002 -\n")
	for _, unit := range []string{"ws-ssh-agent@old", "ws-git-proxy@old", "ws-apt-cache@old", "ws-apt-cache@lab"} {
		h.Links[wantsDir+"/"+unit+".socket"] = "/etc/systemd/system/" + unit + ".socket"
	}
	return h
}

// Run plays incus over the host's guest and volumes.
func (h *host) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	line := strings.Join(append([]string{name}, args...), " ")
	vol, deletes := strings.CutPrefix(line, "incus storage volume delete ws ")
	switch {
	case line == h.stuck:
		return nil, errStuck
	case line == "incus delete --force old":
		h.guest, h.forks = false, append(h.forks, h.late...)
		if h.stuck == "the delete's end" {
			return nil, errStuck
		}
	case strings.HasPrefix(line, "incus storage volume list ws "):
		return []byte(strings.Join(h.volumes, "\n")), nil
	case deletes:
		h.volumes = slices.DeleteFunc(h.volumes, func(v string) bool { return v == vol })
	default:
		return h.Machine.Run(ctx, name, args...)
	}
	return nil, nil
}

func (h *host) RunRoot(ctx context.Context, name string, args ...string) ([]byte, error) {
	if strings.Join(append([]string{name}, args...), " ") == h.stuck {
		return nil, errStuck
	}
	return h.Machine.RunRoot(ctx, name, args...)
}

func (h *host) WriteAtomic(path string, data []byte, a effect.Attrs) error {
	if h.stuck == "write "+path {
		return errStuck
	}
	return h.Machine.WriteAtomic(path, data, a)
}

// hostUnits are systemd's units of the host, where a disable takes the socket's link away.
type hostUnits struct {
	*effecttest.Units
	h *host
}

func (u hostUnits) Stop(ctx context.Context, name string) error {
	if u.h.stuck == "stop "+name {
		return errStuck
	}
	return u.Units.Stop(ctx, name)
}

func (u hostUnits) Disable(ctx context.Context, names ...string) error {
	for _, n := range names {
		if u.h.stuck == "disable "+n {
			return errStuck
		}
		delete(u.h.Links, wantsDir+"/"+n)
	}
	return u.Units.Disable(ctx, names...)
}

// hostForks are the host's fork service.
type hostForks struct{ h *host }

func (f hostForks) Reload(context.Context) error {
	f.h.reloads++
	if f.h.stuck == "reload" {
		return errStuck
	}
	return nil
}

func (f hostForks) List(context.Context) ([]wire.Entry, error) {
	f.h.lists++
	if f.h.stuck == fmt.Sprintf("list %d", f.h.lists) {
		return nil, errStuck
	}
	entries := []wire.Entry{{Name: "lab-1", Parent: "lab"}}
	for _, name := range f.h.forks {
		entries = append(entries, wire.Entry{Name: name, Parent: "old"})
	}
	return entries, nil
}

func (f hostForks) Remove(_ context.Context, req wire.RemoveRequest) (wire.RemoveReply, error) {
	if req.Check {
		if f.h.stuck == "check "+req.Name {
			return wire.RemoveReply{}, errStuck
		}
	} else {
		if f.h.stuck == "remove "+req.Name {
			return wire.RemoveReply{}, errStuck
		}
		f.h.forks = slices.DeleteFunc(f.h.forks, func(n string) bool { return n == req.Name })
	}
	return wire.RemoveReply{Forks: []string{req.Name}}, nil
}

// remains names all that the host holds of old, in the order of its removal.
func (h *host) remains() string {
	all := slices.Clone(h.forks)
	if h.guest {
		all = append(all, "old")
	}
	all = append(all, h.volumes[1:]...)
	for _, s := range []string{"ws-ssh-agent@old", "ws-git-proxy@old", "ws-apt-cache@old"} {
		if _, ok := h.Links[wantsDir+"/"+s+".socket"]; ok {
			all = append(all, s)
		}
	}
	if _, ok := h.Dirs["/run/ws/guests/old"]; ok {
		all = append(all, "directory")
	}
	if strings.Contains(string(h.Files[incus.DirsConf]), "/run/ws/guests/old ") {
		all = append(all, "line")
	}
	return strings.Join(all, " ")
}

// read reads what is left of old.
func (h *host) read(ctx context.Context) (Removal, error) {
	var held []incus.Instance
	if h.guest {
		held = []incus.Instance{{Name: "old", Profiles: []string{incus.ProfileName}}}
	}
	return Host{M: h, U: hostUnits{h.units, h}, Forks: hostForks{h}}.Read(ctx, held, "old")
}

// remove reads what is left of old and removes it. It gives the question's names, the lines and the
// warnings.
func (h *host) remove(t *testing.T) (data, said, warned []string, err error) {
	t.Helper()
	r, err := h.read(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if none := h.remains() == ""; r.None() != none {
		t.Errorf("None = %v over %q", r.None(), h.remains())
	}
	err = r.Run(t.Context(), func(l string) { said = append(said, l) }, func(l string) { warned = append(warned, l) })
	return r.Data(), said, warned, err
}

func TestRunRemovesAllThatTheGuestLeaves(t *testing.T) {
	t.Parallel()
	h := newHost()
	data, said, warned, err := h.remove(t)
	if err != nil || len(warned) > 0 {
		t.Fatalf("err %v, warned %q", err, warned)
	}
	if want := []string{"its disk", "its snapshots", "its Docker volume old-docker", "its claude volume old-claude",
		"its history volume old-history", "its forks old-1, none of which holds work"}; !slices.Equal(data, want) {
		t.Errorf("data %q, want %q", data, want)
	}
	if want := []string{"removed the fork old-1", "deleted the guest old", "deleted its Docker volume old-docker",
		"deleted its claude volume old-claude", "deleted its history volume old-history",
		"stopped and disabled its agent's socket ws-ssh-agent@old.socket",
		"stopped and disabled its git proxy's socket ws-git-proxy@old.socket",
		"stopped and disabled its apt cache's socket ws-apt-cache@old.socket",
		"deleted its directory /run/ws/guests/old and its line of " + incus.DirsConf}; !slices.Equal(said, want) {
		t.Errorf("said %q, want %q", said, want)
	}
	_, lab := h.Dirs["/run/ws/guests/lab"]
	if h.remains() != "" || h.reloads != 1 || !lab || !slices.Equal(h.volumes, []string{"lab-docker"}) {
		t.Errorf("left %q after %d reloads, with lab's directory %v and the volumes %q; want lab's alone", h.remains(), h.reloads, lab, h.volumes)
	}
}

// A failure before the guest is deleted keeps it and all that it leaves. One after that keeps the
// failed row and those that wait for it. The rerun, which finds all steps well, then leaves nothing.
func TestARerunRemovesWhatAFailedStepLeft(t *testing.T) {
	t.Parallel()
	const all = "old-docker old-claude old-history ws-ssh-agent@old ws-git-proxy@old ws-apt-cache@old directory line"
	for _, tc := range []struct {
		stuck, left string
		errs        []string
	}{
		{"remove old-1", "old-1 old " + all, []string{"remove the fork old-1 with its forks: busy, so the guest stays"}},
		{"list 2", "old-1 old " + all, []string{"list the forks of old: busy, so the guest stays"}},
		{"incus delete --force old", "old " + all, []string{"delete the guest old: busy"}},
		{"the delete's end", "old-2 " + all, []string{"delete the guest old: busy"}},
		{"list 3", "old-2 old-claude old-history", []string{"its forks: list the forks of old: busy",
			"its claude volume old-claude: its forks go first", "its history volume old-history: its forks go first"}},
		{"remove old-2", "old-2 old-claude old-history", []string{"its forks: remove the fork old-2 with its forks: busy",
			"its claude volume old-claude: its forks go first", "its history volume old-history: its forks go first"}},
		{"incus storage volume delete ws old-docker", "old-docker", []string{"its Docker volume old-docker: "}},
		{"incus storage volume delete ws old-claude", "old-claude", []string{"its claude volume old-claude: "}},
		{"incus storage volume delete ws old-history", "old-history", []string{"its history volume old-history: "}},
		{"stop ws-ssh-agent@old.socket", "ws-ssh-agent@old directory line", []string{
			"its agent's socket ws-ssh-agent@old.socket: busy", "its directory /run/ws/guests/old: its sockets go first"}},
		{"stop ws-git-proxy@old.service", "ws-git-proxy@old directory line", []string{"its git proxy's socket ws-git-proxy@old.socket: busy"}},
		{"disable ws-apt-cache@old.socket", "ws-apt-cache@old directory line", []string{"its apt cache's socket ws-apt-cache@old.socket: busy"}},
		{"write " + incus.DirsConf, "directory line", []string{"its directory /run/ws/guests/old: busy"}},
		{"rm -rf -- /run/ws/guests/old", "directory", []string{"its directory /run/ws/guests/old: busy"}},
	} {
		h := newHost()
		h.late, h.stuck = []string{"old-2"}, tc.stuck
		_, _, _, err := h.remove(t)
		if err == nil || h.remains() != tc.left {
			t.Errorf("%s: err %v, left %q, want %q", tc.stuck, err, h.remains(), tc.left)
			continue
		}
		for _, want := range append(tc.errs, "Run ws ubuntu host guests remove old again") {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("%s: err %q lacks %q", tc.stuck, err, want)
			}
		}
		if dir := strings.Contains(tc.left, "directory"); (h.reloads == 0) != dir {
			t.Errorf("%s: %d reloads, want one once the directory is gone", tc.stuck, h.reloads)
		}
		h.stuck = ""
		if _, _, _, err := h.remove(t); err != nil || h.remains() != "" {
			t.Errorf("%s: the rerun = %v, and left %q", tc.stuck, err, h.remains())
		}
	}
}

// What the read cannot tell, the question cannot name, so the command ends before it.
func TestReadFailsOnWhatItCannotTell(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ stuck, want string }{
		{"check old-1", "check the forks of old-1: busy"},
		{"incus storage volume list ws type=custom --format csv --columns n", "busy"},
	} {
		h := newHost()
		h.stuck = tc.stuck
		if _, err := h.read(t.Context()); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err = %v, want %q", tc.stuck, err, tc.want)
		}
	}
}

func TestADownForkServiceWarnsOfTheListener(t *testing.T) {
	t.Parallel()
	h := newHost()
	h.stuck = "reload"
	if _, _, warned, err := h.remove(t); err != nil || len(warned) != 1 || !strings.Contains(warned[0], "listener: busy") {
		t.Errorf("warned %q, err %v, want one warning", warned, err)
	}
}
