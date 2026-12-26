package sshagent

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/engine/core/resource/file"
	"github.com/zadykian/ws/engine/core/resource/systemd"
	"github.com/zadykian/ws/ubuntu/guestsockets"
)

// WS is the ws that serves each key, as its service names it.
const WS = "/usr/local/bin/ws"

// Sockets are each guest's socket, whose service is the guest's agent.
const Sockets = guestsockets.Prefix("ws-ssh-agent")

// runDir and guestsRunDir hold the sockets. The guest's socket makes any parent it lacks with its
// DirectoryMode, 0700 and root's, which closes the directories to a guest's id until a reboot.
const (
	runDir       = "/run/ws"
	guestsRunDir = runDir + "/guests"
)

// binaries are what the processes of the form's agent run: ws, and behind it ssh-tpm-agent.
func (f form) binaries() []string {
	if f == inTPM {
		return []string{WS, TPMAgent}
	}
	return []string{WS}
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
		rs = append(rs, staleAgent{m: m, u: u, service: k.Service, binaries: f.binaries()})
	}
	return rs, nil
}

// staleAgent restarts an agent of which a process runs a binary since replaced, as by a new ws or an
// upgrade: the process's binary is then the deleted one.
type staleAgent struct {
	m        effect.Machine
	u        effect.Units
	service  string
	binaries []string
}

// Plan reads the agent's processes, which its control group lists where its service is active.
func (s staleAgent) Plan(ctx context.Context) ([]resource.Change, error) {
	st, err := s.u.State(ctx, s.service)
	if err != nil || !st.Active {
		return nil, err
	}
	out, err := s.m.Run(ctx, "systemctl", "show", "-P", "ControlGroup", s.service)
	if err != nil {
		return nil, err
	}
	// An agent that ended since systemd's answer has no group: the next start runs the binaries in place.
	group := strings.TrimSpace(string(out))
	if group == "" {
		return nil, nil
	}
	pids, err := s.m.ReadFile(path.Join("/sys/fs/cgroup", group, "cgroup.procs"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var want []string
	for _, binary := range s.binaries {
		if info, err := s.m.Stat(binary); err == nil && info.Link != "" {
			binary = info.Link
		}
		want = append(want, binary)
	}
	for pid := range strings.FieldsSeq(string(pids)) {
		exe, err := s.m.Stat("/proc/" + pid + "/exe")
		if err != nil || slices.Contains(want, exe.Link) {
			// A process that ended since the list runs no stale binary.
			continue
		}
		return []resource.Change{restart{u: s.u, service: s.service,
			why: "whose binary " + exe.Link + " is not " + strings.Join(want, " or ")}}, nil
	}
	return nil, nil
}

type restart struct {
	u       effect.Units
	service string
	why     string
}

func (r restart) String() string { return fmt.Sprintf("restart %s, %s", r.service, r.why) }

func (r restart) Apply(ctx context.Context) error { return r.u.Restart(ctx, r.service) }
