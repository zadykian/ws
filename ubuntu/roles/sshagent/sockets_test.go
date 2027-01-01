package sshagent

import (
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// ciGroup is the control group of ci's agent, as systemd escapes it.
const ciGroup = `/system.slice/system-ws\x2dssh\x2dagent.slice/ws-ssh-agent@ci.service`

func TestKeysStartsTheAgentsSockets(t *testing.T) {
	t.Parallel()
	m, u := keysMachine(false), &effecttest.Units{}
	got, err := settle(m, u, "ci")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"enable ws-ssh-agent-host.socket", "start ws-ssh-agent-host.socket", "enable ws-ssh-agent@ci.socket", "start ws-ssh-agent@ci.socket"} {
		if !slices.Contains(got, want) {
			t.Errorf("plan %q lacks %q", got, want)
		}
	}
}

func TestKeysServesTheValuesGuestsAlone(t *testing.T) {
	t.Parallel()
	m := keysMachine(false)
	for _, d := range []string{"/var/lib/ws/keys", "/var/lib/ws/keys/guests", "/var/lib/ws/keys/guests/gone"} {
		m.Dirs[d] = 0o700
	}
	const wants = "/etc/systemd/system/sockets.target.wants"
	m.Dirs[wants] = 0o755
	m.Links[wants+"/ws-ssh-agent@gone.socket"] = "/etc/systemd/system/ws-ssh-agent@.socket"
	u := &effecttest.Units{States: map[string]effect.UnitState{
		"ws-ssh-agent@gone.socket": {Enabled: true, Active: true}, "ws-ssh-agent@gone.service": {Active: true},
	}}
	got, err := settle(m, u, "ci")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"stop ws-ssh-agent@gone.socket", "stop ws-ssh-agent@gone.service", "disable ws-ssh-agent@gone.socket", "start ws-ssh-agent@ci.socket"} {
		if !slices.Contains(got, want) {
			t.Errorf("plan %q lacks %q", got, want)
		}
	}
	for _, line := range got {
		if strings.Contains(line, "guests/gone") {
			t.Errorf("plan %q touches a gone guest's key: %q", got, line)
		}
	}
	if _, ok := m.Dirs["/var/lib/ws/keys/guests/gone"]; !ok {
		t.Error("the gone guest's key directory went, want it kept")
	}
}

func TestKeysRestartsAnAgentOfAReplacedWS(t *testing.T) {
	t.Parallel()
	m := keysMachine(false)
	u := &effecttest.Units{}
	m.Results["systemctl show -P ControlGroup ws-ssh-agent@ci.service"] = effecttest.Result{Out: []byte(ciGroup + "\n")}
	m.Files["/sys/fs/cgroup"+ciGroup+"/cgroup.procs"] = []byte("42\n")
	m.Links["/proc/42/exe"] = WS
	if _, err := settle(m, u, "ci"); err != nil {
		t.Fatal(err)
	}
	// A guest's first request starts its agent.
	u.States["ws-ssh-agent@ci.service"] = effect.UnitState{Active: true}
	if got, err := settle(m, u, "ci"); err != nil || got != nil {
		t.Errorf("the agent on the ws in place: %q, %v; want nothing", got, err)
	}
	// An update leaves the running agent on the deleted ws.
	m.Links["/proc/42/exe"] = WS + " (deleted)"
	got, err := settle(m, u, "ci")
	want := []string{"restart ws-ssh-agent@ci.service, whose binary " + WS + " (deleted) is not " + WS}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("%q, %v; want %q", got, err, want)
	}
}

func TestKeysOpensTheDirectoriesAboveTheSockets(t *testing.T) {
	t.Parallel()
	m := keysMachine(false)
	got, err := settle(m, &effecttest.Units{}, "ci")
	if err != nil {
		t.Fatal(err)
	}
	at := func(line string) int { return slices.Index(got, line) }
	root, guests, start := at("create directory /run/ws, owner 0:0, mode 755"), at("create directory /run/ws/guests, owner 0:0, mode 755"), at("start ws-ssh-agent@ci.socket")
	if root < 0 || guests < root || start < guests {
		t.Errorf("plan %q: want /run/ws and /run/ws/guests made, in that order, before the socket starts", got)
	}
	// A socket that made them would have left them 0700, shut to a guest's id.
	m.Dirs[guestsRunDir] = 0o700
	if got, err := settle(m, &effecttest.Units{}, "ci"); err != nil || !slices.Contains(got, "set owner 0:0 and mode 755 of /run/ws/guests") {
		t.Errorf("a closed /run/ws/guests: %q, %v; want its mode set", got, err)
	}
}
