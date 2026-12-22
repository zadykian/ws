package sshagent

import (
	"context"
	"fmt"
	"strings"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/engine/core/resource/file"
	"github.com/zadykian/ws/engine/core/resource/systemd"
	"github.com/zadykian/ws/ubuntu/guestsockets"
)

// WS is the ws that ws's agent runs, as its service names it.
const WS = "/usr/local/bin/ws"

// Sockets are each guest's socket, whose service is the guest's agent.
const Sockets = guestsockets.Prefix("ws-ssh-agent")

// runDir and guestsRunDir hold the sockets. The guest's socket makes any parent it lacks with its
// DirectoryMode, 0700 and root's, which closes the directories to a guest's id until a reboot.
const (
	runDir       = "/run/ws"
	guestsRunDir = runDir + "/guests"
)

// binary is what the agent of the form runs.
func (f form) binary() string {
	if f == inTPM {
		return "/usr/bin/ssh-tpm-agent"
	}
	return WS
}

// sockets are the directories above the sockets, then the host's agent's socket and each guest's,
// enabled and running. A guest gone from guests has its socket and its agent stopped, its key kept.
// Last, an agent of keys whose binary was replaced restarts.
func sockets(m effect.Machine, u effect.Units, f form, keys []Key, guests []string) ([]resource.Resource, error) {
	rs := []resource.Resource{
		file.Dir{M: m, Path: runDir, Mode: 0o755},
		file.Dir{M: m, Path: guestsRunDir, Mode: 0o755},
		systemd.Unit{M: m, U: u, Name: "ws-ssh-agent-host.socket", Enabled: true, Run: systemd.Running},
	}
	units, err := Sockets.Units(m, u, guests)
	if err != nil {
		return nil, err
	}
	rs = append(rs, units...)
	for _, k := range keys {
		rs = append(rs, staleAgent{m: m, u: u, service: k.Service, binary: f.binary()})
	}
	return rs, nil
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

type restart struct {
	u       effect.Units
	service string
	why     string
}

func (r restart) String() string { return fmt.Sprintf("restart %s, %s", r.service, r.why) }

func (r restart) Apply(ctx context.Context) error { return r.u.Restart(ctx, r.service) }
