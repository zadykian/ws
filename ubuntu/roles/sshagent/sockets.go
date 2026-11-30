package sshagent

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/engine/core/resource/file"
	"github.com/zadykian/ws/engine/core/resource/systemd"
	"github.com/zadykian/ws/ubuntu/values"
)

// WS is the ws that ws's agent runs, as its service names it.
const WS = "/usr/local/bin/ws"

// socketsWants holds a link to each socket that boot starts, the guests' agents' among them.
const socketsWants = "/etc/systemd/system/sockets.target.wants"

// runDir and guestsRunDir hold the sockets. The guest's socket makes any parent it lacks with its
// DirectoryMode, 0700 and root's, which closes the directories to a guest's id until a reboot.
const (
	runDir       = "/run/ws"
	guestsRunDir = runDir + "/guests"
)

// guestName is the form of a guest's name, as values checks it, which a directory or a socket
// must have to stand for a guest.
var guestName = regexp.MustCompile(`^[a-z]([a-z0-9-]*[a-z0-9])?$`)

// binary is what the agent of the form runs.
func (f form) binary() string {
	if f == inTPM {
		return "/usr/bin/ssh-tpm-agent"
	}
	return WS
}

// sockets are the directories above the sockets, then the host's agent's socket and each guest's,
// enabled and running. A guest gone from guests has its socket stopped and disabled, its key kept.
// Last, an agent of keys whose binary was replaced restarts.
func sockets(m effect.Machine, u effect.Units, f form, keys []Key, guests []string) ([]resource.Resource, error) {
	rs := []resource.Resource{
		file.Dir{M: m, Path: runDir, Mode: 0o755},
		file.Dir{M: m, Path: guestsRunDir, Mode: 0o755},
		systemd.Unit{M: m, U: u, Name: "ws-ssh-agent-host.socket", Enabled: true, Run: systemd.Running},
	}
	for _, g := range guests {
		rs = append(rs, systemd.Unit{M: m, U: u, Name: "ws-ssh-agent@" + g + ".socket", Enabled: true, Run: systemd.Running})
	}
	gone, err := goneGuests(m, guests)
	if err != nil {
		return nil, err
	}
	for _, g := range gone {
		rs = append(rs, systemd.Unit{M: m, U: u, Name: "ws-ssh-agent@" + g + ".socket", Disabled: true, Run: systemd.Stopped})
	}
	for _, k := range keys {
		rs = append(rs, staleAgent{m: m, u: u, service: k.Service, binary: f.binary()})
	}
	return rs, nil
}

// StopGuest disables and stops the guest name's agent's socket and its agent, as before its
// directory of sockets goes. Its key stays.
func StopGuest(ctx context.Context, u effect.Units, name string) error {
	socket := "ws-ssh-agent@" + name + ".socket"
	if err := u.Disable(ctx, socket); err != nil {
		return err
	}
	if err := u.Stop(ctx, socket); err != nil {
		return err
	}
	return u.Stop(ctx, GuestKey(name).Service)
}

// goneGuests are the guests that hold a key directory or an enabled socket, but that guests lacks.
func goneGuests(m effect.Machine, guests []string) ([]string, error) {
	var gone []string
	add := func(name string) {
		if guestName.MatchString(name) && !slices.Contains(guests, name) && !slices.Contains(gone, name) {
			gone = append(gone, name)
		}
	}
	dirs, err := m.ReadDir(path.Join(values.SSHAgentKeyDir, "guests"))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	for _, d := range dirs {
		add(d)
	}
	wants, err := m.ReadDir(socketsWants)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	for _, w := range wants {
		if name, ok := strings.CutPrefix(w, "ws-ssh-agent@"); ok {
			if name, ok := strings.CutSuffix(name, ".socket"); ok {
				add(name)
			}
		}
	}
	slices.Sort(gone)
	return gone, nil
}

// staleAgent restarts an agent that runs a binary since replaced, as by a new ws or an upgrade:
// its process's binary is then the deleted one.
type staleAgent struct {
	m       effect.Machine
	u       effect.Units
	service string
	binary  string
}

// Plan reads the agent's process, which runs where its service is active.
func (s staleAgent) Plan(ctx context.Context) ([]resource.Change, error) {
	st, err := s.u.State(ctx, s.service)
	if err != nil || !st.Active {
		return nil, err
	}
	out, err := s.m.Run(ctx, "systemctl", "show", "-P", "MainPID", s.service)
	if err != nil {
		return nil, err
	}
	pid := strings.TrimSpace(string(out))
	if pid == "" || pid == "0" {
		return nil, nil
	}
	exe, err := s.m.Stat("/proc/" + pid + "/exe")
	if err != nil {
		// The process ended since systemd's answer: the next start runs the binary in place.
		return nil, nil //nolint:nilerr // a process that ended runs no stale binary
	}
	want := s.binary
	if info, err := s.m.Stat(s.binary); err == nil && info.Link != "" {
		want = info.Link
	}
	if exe.Link == want {
		return nil, nil
	}
	return []resource.Change{restart{u: s.u, service: s.service, why: "whose binary " + exe.Link + " is not " + want}}, nil
}

// restart restarts an agent's service.
type restart struct {
	u       effect.Units
	service string
	why     string
}

func (r restart) String() string { return fmt.Sprintf("restart %s, %s", r.service, r.why) }

func (r restart) Apply(ctx context.Context) error { return r.u.Restart(ctx, r.service) }
