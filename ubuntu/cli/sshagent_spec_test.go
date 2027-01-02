package cli

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
)

const (
	agentSocketFile  = "/etc/systemd/system/ws-ssh-agent.socket"
	agentServiceFile = "/etc/systemd/system/ws-ssh-agent.service"
	// agentAgeCheck starts the live command of the agent's service. The socket's is the git proxy's.
	agentAgeCheck = "sh -c readlink \"/proc/$(systemctl show -P MainPID ws-ssh-agent.service)/exe\""
	// agentTwo lists ci after lab.
	agentTwo = guestsFile + "  - {name: ci, address: 10.99.72.11, cpu: 2, memory: 4GiB, disk: 100GiB, docker: 100GiB}\n"
)

// agentUnits are the units that run the agent, in their order.
var agentUnits = []string{"service/sshagent", "service/sshagent-daemon", "state/sshagent-links"}

// agentMachine is a host of the values yml whose sockets are there, and whose agent runs the ws in
// place with each guest's key.
func agentMachine(yml string) *effecttest.Machine {
	m := gitProxyMachine(yml)
	m.Starts[agentAgeCheck] = effecttest.Result{Out: []byte("/usr/local/bin/ws\n")}
	return m
}

// The agent runs before all that leads to the guests, so that none starts with no agent. The unit of
// its keys makes /run/ws/guests 0755, which the socket would make 0700.
func TestTheAgentRunsBeforeTheGuests(t *testing.T) {
	t.Parallel()
	before(t, "service/incus-guest-out", "state/sshagent-keys", "state/incus-guests")
	before(t, "state/sshagent-keys", "service/sshagent")
	before(t, "service/sshagent", "service/sshagent-daemon")
	before(t, "service/sshagent-daemon", "state/sshagent-links", "service/secrets-key-tmpfs", "state/incus-guests")
}

// One socket unit holds a socket of each guest's, and one service loads each guest's key by the
// name in its seal. Its memory grows by the guest. A second run changes nothing.
func TestTheAgentServesEveryGuest(t *testing.T) {
	t.Parallel()
	for yml, want := range map[string]struct{ sockets, keys, goLimit, memory string }{
		guestsFile: {"ListenStream=/run/ws/guests/lab/ssh-agent.sock\n",
			"LoadCredentialEncrypted=sign-lab:/var/lib/ws/keys/guests/lab/sign.cred\n", "Environment=GOMEMLIMIT=32MiB", "MemoryMax=64M"},
		agentTwo: {"ListenStream=/run/ws/guests/lab/ssh-agent.sock\nListenStream=/run/ws/guests/ci/ssh-agent.sock\n",
			"LoadCredentialEncrypted=sign-lab:/var/lib/ws/keys/guests/lab/sign.cred\n" +
				"LoadCredentialEncrypted=sign-ci:/var/lib/ws/keys/guests/ci/sign.cred\n", "Environment=GOMEMLIMIT=64MiB", "MemoryMax=96M"},
	} {
		m, u := agentMachine(yml), &effecttest.Units{}
		specs := loadHost(t, kind.Env{M: m, U: u}, hostLoaded(t, m))
		applyUnit(t, specs, "service/sshagent")
		applyUnit(t, specs, "service/sshagent-daemon")
		if got := string(m.Files[agentSocketFile]); !strings.Contains(got, "[Socket]\n"+want.sockets+"SocketMode=0666\n") {
			t.Errorf("%s:\n%s\nwant in it the sockets\n%s", agentSocketFile, got, want.sockets)
		}
		service := string(m.Files[agentServiceFile])
		if !strings.Contains(service, "\n"+want.keys+"DynamicUser=yes\n") {
			t.Errorf("%s:\n%s\nwant in it the keys\n%s", agentServiceFile, service, want.keys)
		}
		for _, line := range []string{"ExecStart=/usr/local/bin/ws ubuntu host sshagent serve", "RestartSec=5", want.goLimit, want.memory,
			"MemorySwapMax=0", "RestrictAddressFamilies=AF_UNIX", "WantedBy=multi-user.target"} {
			if !slices.Contains(strings.Split(service, "\n"), line) {
				t.Errorf("%s has no line %q:\n%s", agentServiceFile, line, service)
			}
		}
		for _, name := range []string{"ws-ssh-agent.socket", "ws-ssh-agent.service"} {
			if st := u.States[name]; !st.Active || !st.Enabled {
				t.Errorf("%s is %+v, want it enabled and active", name, st)
			}
		}
		for _, name := range agentUnits {
			if got := applyUnit(t, loadHost(t, kind.Env{M: m, U: u}, hostLoaded(t, m)), name); len(got) != 0 {
				t.Errorf("the second run of %s: %q, want nothing", name, got)
			}
		}
	}
}

// A socket whose file went restarts the socket unit. A process of a replaced ws, or one that started
// before a guest's key was made, restarts the service alone.
func TestTheAgentRestartsOnWhatItLacks(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ unit, check, prints, restarts string }{
		{"service/sshagent", gitProxySocksCheck, "/run/ws/guests/lab/ssh-agent.sock is missing\n", "ws-ssh-agent.socket"},
		{"service/sshagent-daemon", agentAgeCheck, "/usr/local/bin/ws (deleted)\n", "ws-ssh-agent.service"},
		{"service/sshagent-daemon", agentAgeCheck, "/usr/local/bin/ws\nthe key of lab is not loaded\n", "ws-ssh-agent.service"},
	} {
		m, u := agentMachine(guestsFile), &effecttest.Units{}
		specs := loadHost(t, kind.Env{M: m, U: u}, hostLoaded(t, m))
		applyUnit(t, specs, "service/sshagent")
		applyUnit(t, specs, "service/sshagent-daemon")
		u.Calls = nil
		m.Starts[tc.check] = effecttest.Result{Out: []byte(tc.prints)}
		applyUnit(t, specs, tc.unit)
		if want := []string{"restart " + tc.restarts}; !slices.Equal(u.Calls, want) {
			t.Errorf("with %q, systemd got %q, want %q", tc.prints, u.Calls, want)
		}
	}
}

// An empty list leaves no file of the two units and no link to them, and stops both, so that no
// process keeps a key.
func TestTheAgentOfNoGuestIsGone(t *testing.T) {
	t.Parallel()
	m, u := agentMachine(guestsFile), &effecttest.Units{}
	for _, name := range agentUnits {
		applyUnit(t, loadHost(t, kind.Env{M: m, U: u}, hostLoaded(t, m)), name)
	}
	m.Files[hostVars] = []byte("WS_SLOT: 9\nWS_INCUS_GUESTS: []\n")
	const links = "/etc/systemd/system/sockets.target.wants/ws-ssh-agent.socket /etc/systemd/system/multi-user.target.wants/ws-ssh-agent.service"
	m.Starts[asRoot+"sh -c for l; do [ ! -L "] = effecttest.Result{Err: effecttest.ExitError(1)}
	m.Results[asRoot+"rm -f -- "+links] = effecttest.Result{}
	for _, name := range agentUnits {
		applyUnit(t, loadHost(t, kind.Env{M: m, U: u}, hostLoaded(t, m)), name)
	}
	for _, file := range []string{agentSocketFile, agentServiceFile} {
		if text, ok := m.Files[file]; ok {
			t.Errorf("%s stays: %q", file, text)
		}
	}
	for _, name := range []string{"ws-ssh-agent.socket", "ws-ssh-agent.service"} {
		if u.States[name].Active {
			t.Errorf("%s runs, want it stopped", name)
		}
	}
	if !slices.ContainsFunc(m.Calls, func(call string) bool { return strings.HasSuffix(call, "rm -f -- "+links) }) {
		t.Errorf("calls %q remove no link", m.Calls)
	}
}

// The script prints the running binary, then each guest whose loaded key is not newer than its seal,
// or is missing. Here the running process is the test's own.
func TestTheAgentFindsAKeyMadeAfterItsStart(t *testing.T) {
	t.Parallel()
	held, keys := t.TempDir(), t.TempDir()
	bins, self := ownPID(t)
	now := time.Now()
	for guest, loaded := range map[string]time.Time{"fresh": now.Add(time.Minute), "anew": now.Add(-time.Minute), "added": {}} {
		if err := os.Mkdir(filepath.Join(keys, guest), 0o700); err != nil {
			t.Fatal(err)
		}
		dated(t, filepath.Join(keys, guest, "sign.cred"), now)
		if !loaded.IsZero() {
			dated(t, filepath.Join(held, "sign-"+guest), loaded)
		}
	}
	s := script(t, "sshagent", "MainPID")
	got := shell(t, bins, s, held, keys, "fresh", "anew", "added")
	if want := self + "\nthe key of anew is not loaded\nthe key of added is not loaded\n"; got != want {
		t.Errorf("the script printed %q, want %q", got, want)
	}
	if got := shell(t, bins, s, held, keys, "fresh"); got != self+"\n" {
		t.Errorf("with each key loaded, the script printed %q, want the binary alone", got)
	}
}
