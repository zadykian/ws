package facts

import (
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/internal/sshcfg"
	"github.com/zadykian/ws/internal/tailnet"
	"github.com/zadykian/ws/macos/internal/tscli/tsclitest"
	"github.com/zadykian/ws/macos/values"
)

// slotted is a server's file at slot s. Its public port is its slot's, so two servers clash on a
// shared slot alone.
func slotted(s string) string {
	n, _ := strconv.Atoi(s)
	return values.Text("WS_SLOT", s, "WS_PUBLIC_ADDRESS", "203.0.113.7", "WS_PUBLIC_SSH_PORT", strconv.Itoa(22000+n))
}

const cardKey = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIDdikQM808YDkmYW0ObQgHb3xHScXeiC3U0uqhOqJz2I"

// env is the process's environment of a user v, with no WS_SERVERS and no WS_KEYS.
func env(k string) string {
	return map[string]string{"USER": "v", "HOME": "/Users/v"}[k]
}

// mac is a machine with a file for each server, its text by name. ssh takes each server's block, and
// mise has no gh yet.
func mac(servers map[string]string) *effecttest.Machine {
	m := effecttest.NewMachine()
	m.Results["mktemp -d"] = effecttest.Result{Out: []byte("/tmp/x\n")}
	m.Results["rm -rf /tmp/x"] = effecttest.Result{}
	m.Dirs["/etc/ws/servers"] = 0o755
	for name, text := range servers {
		m.Dirs["/etc/ws/servers/"+name] = 0o755
		m.Files["/etc/ws/servers/"+name+"/values.yml"] = []byte(text)
		for _, file := range []string{"new", "whole"} {
			m.Results["ssh -T -G -F /tmp/x/"+file+" host."+name] = effecttest.Result{}
			m.Results["ssh -T -G -F /tmp/x/"+file+" "+name] = effecttest.Result{
				Out: []byte("user root\nhostname main." + name + "\nproxyjump host." + name + "\n")}
			m.Results["ssh -T -G -F /tmp/x/"+file+" probe."+name] = effecttest.Result{Out: []byte("user root\nproxyjump host." + name + "\n")}
		}
	}
	return m
}

func TestReadListsEachServer(t *testing.T) {
	t.Parallel()
	m := mac(map[string]string{
		"srv": slotted("0"),
		"lab": values.Text("WS_SLOT", "1", "WS_PUBLIC_ADDRESS", "198.51.100.7", "WS_PUBLIC_SSH_PORT", "22"),
	})
	f, err := Read(t.Context(), m, env, "/p")
	if err != nil {
		t.Fatal(err)
	}
	if f.User != "v" || f.Home != "/Users/v" || len(f.Servers) != 2 {
		t.Fatalf("facts = %+v, want v, /Users/v and two servers", f)
	}
	lab, srv := f.Servers[0], f.Servers[1]
	if lab.Name != "lab" || lab.Slot != "1" || lab.PublicAddress != "198.51.100.7" || srv.Name != "srv" {
		t.Errorf("servers = %+v, want lab at slot 1, then srv", f.Servers)
	}
}

func TestReadRefusesAClash(t *testing.T) {
	t.Parallel()
	m := mac(map[string]string{"srv": slotted("1"), "lab": slotted("1")})
	if _, err := Read(t.Context(), m, env, "/p"); err == nil || !strings.Contains(err.Error(), "WS_SLOT=1") {
		t.Errorf("read = %v, want the clash of the slot", err)
	}
}

func TestReadRefusesABadValue(t *testing.T) {
	t.Parallel()
	m := mac(map[string]string{"srv": values.Text("WS_SLOT", "99")})
	if _, err := Read(t.Context(), m, env, "/p"); err == nil || !strings.Contains(err.Error(), "server srv") {
		t.Errorf("read = %v, want server srv refused", err)
	}
}

func TestReadWithoutServers(t *testing.T) {
	t.Parallel()
	m := mac(nil)
	delete(m.Dirs, "/etc/ws/servers")
	f, err := Read(t.Context(), m, env, "/p")
	if err != nil || f.User != "v" || len(f.Servers) != 0 || strings.Contains(f.SSH.Config, "Host ") {
		t.Errorf("read = %+v, %v; want the user, no server and no host", f, err)
	}
	for _, c := range m.Calls {
		if strings.HasPrefix(c, "run ssh -T -G") {
			t.Errorf("read ran %q, want no check of no host", c)
		}
	}
}

// statusLine is the app's command line for the status, as the test machine keys it.
var statusLine = tsclitest.Line("status", "--json")

// tailnetOf gives the app's status with one tagged node of each name, at an address from 100.64.0.7
// on.
func tailnetOf(m *effecttest.Machine, names ...string) {
	s := tailnet.Status{BackendState: tailnet.Running, Peer: map[string]tailnet.Peer{}}
	for i, n := range names {
		s.Peer[fmt.Sprintf("k%d", i)] = tailnet.Peer{HostName: n, Tags: []string{tailnet.HostTag}, Online: true,
			TailscaleIPs: []string{fmt.Sprintf("100.64.0.%d", 7+i)}, CurAddr: "198.51.100.7:41641"}
	}
	m.Results[statusLine] = effecttest.Result{Out: tsclitest.StatusJSON(s)}
}

func TestSSHFactsMatchSshcfg(t *testing.T) {
	t.Parallel()
	m := mac(map[string]string{"srv": slotted("0")})
	tailnetOf(m, "srv")
	keys := `[{name: nano, key: "` + cardKey + `", card: true}, {name: ipad, key: "` + cardKey + `"}, ` +
		`{name: spare, key: "` + cardKey + `", card: true}]`
	f, err := Read(t.Context(), m, func(k string) string {
		if k == "WS_KEYS" {
			return keys
		}
		return env(k)
	}, "/p")
	if err != nil {
		t.Fatal(err)
	}
	want := sshcfg.Config(sshcfg.Inputs{
		Hosts:        []sshcfg.Host{{Name: "srv", Tailnet: netip.MustParseAddr("100.64.0.7"), Fallback: "203.0.113.7", Port: 22000}},
		Patterns:     "UseKeychain",
		IdentityPubs: []string{"~/.ssh/nano.pub", "~/.ssh/spare.pub"}, IdentityAgent: "~/.gnupg/S.gpg-agent.ssh",
		AgentLaunch: "/opt/homebrew/bin/gpgconf --launch gpg-agent",
		Await:       "/usr/local/bin/ws macos ssh await %C $PPID",
	})
	if f.SSH.Config != want {
		t.Errorf("ssh_config = %q, want sshcfg's %q", f.SSH.Config, want)
	}
	if got := string(m.Files["/tmp/x/new"]); got != want {
		t.Errorf("ssh checked %q, want the text", got)
	}
}

func TestSSHFactsGiveEachHostItsOwnNode(t *testing.T) {
	t.Parallel()
	m := mac(map[string]string{"srv": slotted("0"), "lab": slotted("1")})
	tailnetOf(m, "lab", "srv")
	f, err := Read(t.Context(), m, env, "/p")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Match originalhost host.srv exec \"nc -z -G 1 100.64.0.8 22\"", "Match originalhost host.lab exec \"nc -z -G 1 100.64.0.7 22\""} {
		if !strings.Contains(f.SSH.Config, want) {
			t.Errorf("ssh_config lacks %q:\n%s", want, f.SSH.Config)
		}
	}
}

// A VM never runs the app's command line, which gives no answer where no extension is allowed.
func TestSSHFactsReadNoTailnetOnAVM(t *testing.T) {
	t.Parallel()
	m := mac(map[string]string{"srv": slotted("0")})
	m.Results["sysctl -n kern.hv_vmm_present"] = effecttest.Result{Out: []byte("1\n")}
	tailnetOf(m, "srv")
	f, err := Read(t.Context(), m, env, "/p")
	if err != nil || strings.Contains(f.SSH.Config, "nc -z") || slices.Contains(m.Calls, "run "+statusLine) {
		t.Errorf("read = %q, %v, calls %q; want the fallback alone and no run of the app", f.SSH.Config, err, m.Calls)
	}
}

// With no node, as in CI or before the Mac's login, each host has its fallback alone.
func TestSSHFactsWithNoNodeHoldTheFallbackAlone(t *testing.T) {
	t.Parallel()
	m := mac(map[string]string{"srv": slotted("0")})
	m.Results[statusLine] = effecttest.Result{Err: errors.New("exit status 1")}
	f, err := Read(t.Context(), m, env, "/p")
	if want := "HostName 203.0.113.7\n    Port 22000\n"; err != nil || strings.Contains(f.SSH.Config, "nc -z") ||
		!strings.Contains(f.SSH.Config, want) {
		t.Errorf("read = %q, %v; want %q and no probe of the tailnet", f.SSH.Config, err, want)
	}
}

// A home host and a cloud VM read alike: NAME.local is no way of ssh's.
func TestSSHFactsReachEveryServerAtItsPublicAddressAndPort(t *testing.T) {
	t.Parallel()
	m := mac(map[string]string{
		"hub": values.Text("WS_PUBLIC_ADDRESS", "box.example.com", "WS_PUBLIC_SSH_PORT", "2222"),
		"srv": values.Text("WS_SLOT", "1", "WS_PUBLIC_ADDRESS", "203.0.113.7", "WS_PUBLIC_SSH_PORT", "22022"),
	})
	f, err := Read(t.Context(), m, env, "/p")
	if err != nil || strings.Contains(f.SSH.Config, ".local") {
		t.Errorf("read = %q, %v; want no NAME.local", f.SSH.Config, err)
	}
	for _, want := range []string{"Host host.hub\n    HostName box.example.com\n    Port 2222\n",
		"Host host.srv\n    HostName 203.0.113.7\n    Port 22022\n"} {
		if !strings.Contains(f.SSH.Config, want) {
			t.Errorf("read = %q; want %q", f.SSH.Config, want)
		}
	}
}

func TestSSHFactsRefuseAnOwnHost(t *testing.T) {
	t.Parallel()
	m := mac(map[string]string{"srv": slotted("0")})
	m.Files["/Users/v/.ssh/config"] = []byte("Host srv\n    User other\n")
	if _, err := Read(t.Context(), m, env, "/p"); err == nil || !strings.Contains(err.Error(), "line 1 of ~/.ssh/config") {
		t.Errorf("read = %v, want the own Host refused", err)
	}
}

func TestSSHFactsRefuseWhatSSHRefuses(t *testing.T) {
	t.Parallel()
	m := mac(map[string]string{"srv": slotted("0")})
	m.Results["ssh -T -G -F /tmp/x/new host.srv"] = effecttest.Result{Err: errors.New("exit status 255: bad line")}
	if _, err := Read(t.Context(), m, env, "/p"); err == nil || !strings.Contains(err.Error(), "ssh refuses the config") {
		t.Errorf("read = %v, want ssh's refusal", err)
	}
}

func TestGitFactsSignWithACardsKey(t *testing.T) {
	t.Parallel()
	f, err := Read(t.Context(), mac(nil), env, "/p")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"!/usr/local/bin/gh auth git-credential", "\tdefaultKeyCommand = \"/etc/ws/card-signing-key\"\n",
		"\tprogram = \"/etc/ws/agent-ssh-keygen\"\n"} {
		if !strings.Contains(f.Git.Config, want) {
			t.Errorf("gitconfig lacks %q:\n%s", want, f.Git.Config)
		}
	}
	if !strings.Contains(f.Git.Keygen, "SSH_AUTH_SOCK='/Users/v/.gnupg/S.gpg-agent.ssh'") {
		t.Errorf("keygen = %q, want gpg's socket", f.Git.Keygen)
	}
	// ws's own list holds the iPad's key too, which is no card's.
	for name, text := range map[string]string{"the key's script": f.Git.CardKey, "allowed_signers": f.Git.Signers} {
		if !strings.Contains(text, "yubikey-5c-nano") || strings.Contains(text, "rex-ipad") {
			t.Errorf("%s = %q, want the cards of WS_KEYS alone", name, text)
		}
	}
}

func TestVMFactIsTheHypervisorBit(t *testing.T) {
	t.Parallel()
	for out, want := range map[string]bool{"1\n": true, "0\n": false, "": false} {
		m := mac(nil)
		m.Results["sysctl -n kern.hv_vmm_present"] = effecttest.Result{Out: []byte(out)}
		if f, err := Read(t.Context(), m, env, "/p"); err != nil || f.VM != want {
			t.Errorf("sysctl prints %q: VM = %v, %v; want %v", out, f.VM, err, want)
		}
	}
	if f, err := Read(t.Context(), mac(nil), env, "/p"); err != nil || f.VM {
		t.Errorf("with no sysctl answer: VM = %v, %v; want false and no error", f.VM, err)
	}
}

func TestReadNeedsTheUser(t *testing.T) {
	t.Parallel()
	if _, err := Read(t.Context(), effecttest.NewMachine(), func(string) string { return "" }, "/p"); err == nil {
		t.Error("read with no USER and HOME = nil, want a refusal")
	}
}
