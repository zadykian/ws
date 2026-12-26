package sshcfg_test

import (
	"net/netip"
	"strings"
	"testing"

	"github.com/zadykian/ws/internal/sshcfg"
)

func inputs() sshcfg.Inputs {
	return sshcfg.Inputs{
		Hosts:    []sshcfg.Host{{Name: "srv", Tailnet: netip.MustParseAddr("100.64.0.7"), Fallback: "203.0.113.7", Port: 22022}},
		Patterns: "UseKeychain", IdentityPubs: []string{"~/.ssh/k.pub", "~/.ssh/l.pub"}, IdentityAgent: "~/.ssh/a.sock",
		AgentLaunch: "/bin/agent --start", Await: "/bin/await %C $PPID",
	}
}

const identity = "    IdentityFile ~/.ssh/k.pub\n    IdentityFile ~/.ssh/l.pub\n    IdentitiesOnly yes\n    IdentityAgent \"~/.ssh/a.sock\"\n"

// shared are the lines by which later sessions ride one login, and ssh gives up on a silent server.
const shared = "    ControlMaster auto\n    ControlPersist 30m\n    ControlPath ~/.ssh/ws/%C\n" +
	"    ServerAliveInterval 30\n    ServerAliveCountMax 5\n"

func TestConfigTriesTheTailnetFirstAndFallsBackToThePublicAddress(t *testing.T) {
	t.Parallel()
	got := sshcfg.Config(inputs())
	// The Match line comes first: ssh keeps the first value of a setting, so it beats Host's.
	want := "Match originalhost host.srv exec \"nc -z -G 1 100.64.0.7 22\"\n    HostName 100.64.0.7\n    Port 22\n" +
		"Host host.srv\n    HostName 203.0.113.7\n    Port 22022\n    User root\n    HostKeyAlias host.srv\n" +
		"    StrictHostKeyChecking yes\n    UserKnownHostsFile ~/.ssh/known_hosts\n    ProxyJump none\n" +
		identity + shared
	if !strings.Contains(got, want) {
		t.Errorf("Config lacks the host's two blocks:\n%s", got)
	}
	if !strings.Contains(got, "IgnoreUnknown UseKeychain\n") {
		t.Errorf("Config lacks IgnoreUnknown:\n%s", got)
	}
}

func TestConfigWithNoTailnetNodeHoldsTheFallbackAlone(t *testing.T) {
	t.Parallel()
	in := inputs()
	in.Hosts[0].Tailnet = netip.Addr{}
	got := sshcfg.Config(in)
	if strings.Contains(got, "nc -z") || strings.Contains(got, "100.64") || !strings.Contains(got, "Host host.srv\n    HostName 203.0.113.7\n") {
		t.Errorf("Config holds a probe or an address, or lacks the fallback:\n%s", got)
	}
}

func TestTailnetOfReadsTheHostsOwnBlock(t *testing.T) {
	t.Parallel()
	in := inputs()
	in.Hosts = append(in.Hosts, sshcfg.Host{Name: "sr", Fallback: "203.0.113.8", Port: 22023})
	text := sshcfg.Config(in)
	for name, want := range map[string]netip.Addr{"srv": in.Hosts[0].Tailnet, "sr": {}, "hub": {}} {
		if got := sshcfg.TailnetOf(text, name); got != want {
			t.Errorf("TailnetOf(%s) = %v, want %v, in:\n%s", name, got, want, text)
		}
	}
}

func TestConfigFallsBackToACloudVMsNameAndPort(t *testing.T) {
	t.Parallel()
	in := inputs()
	in.Hosts[0] = sshcfg.Host{Name: "hub", Fallback: "box.example.com", Port: 2222}
	got := sshcfg.Config(in)
	if want := "Host host.hub\n    HostName box.example.com\n    Port 2222\n    User root\n"; !strings.Contains(got, want) {
		t.Errorf("Config lacks %q:\n%s", want, got)
	}
}

func TestConfigReachesAGuestThroughItsHostByOnePattern(t *testing.T) {
	t.Parallel()
	got := sshcfg.Config(inputs())
	want := "Host *.srv\n    ProxyJump host.srv\n    Port 22\n    User root\n" + identity + shared
	if !strings.Contains(got, want) {
		t.Errorf("Config lacks the guests' block %q:\n%s", want, got)
	}
	// ssh_config gives HostKeyAlias no tokens, so a guest's key stays under its name as typed.
	if strings.Count(got, "HostKeyAlias") != 1 {
		t.Errorf("Config holds a HostKeyAlias beside the host's:\n%s", got)
	}
	// A guest's key is trusted at its first login, so the host's block alone refuses an unknown one.
	if strings.Count(got, "StrictHostKeyChecking") != 1 {
		t.Errorf("Config holds a StrictHostKeyChecking beside the host's:\n%s", got)
	}
	if strings.Index(got, "Host *.srv\n") < strings.Index(got, "Host host.srv\n") {
		t.Errorf("Config puts the guests before the host:\n%s", got)
	}
}

func TestConfigTwoHostsInNameOrder(t *testing.T) {
	t.Parallel()
	in := inputs()
	in.Hosts = []sshcfg.Host{
		{Name: "srv", Tailnet: netip.MustParseAddr("100.64.0.7"), Fallback: "203.0.113.7", Port: 22022},
		{Name: "lab", Fallback: "203.0.113.7", Port: 22023},
	}
	got := sshcfg.Config(in)
	lab, srv := strings.Index(got, "\nHost host.lab\n"), strings.Index(got, "\nHost host.srv\n")
	if lab < 0 || srv < lab {
		t.Fatalf("Config does not put lab before srv:\n%s", got)
	}
	for _, want := range []string{
		"Host host.lab\n    HostName 203.0.113.7\n    Port 22023\n    User root\n    HostKeyAlias host.lab\n",
		"Host lab\n    HostName main.lab\n    ProxyJump host.lab\n",
		"Host *.lab\n    ProxyJump host.lab\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("Config lacks %q:\n%s", want, got)
		}
	}
	// Each block ends by the shared lines: a blank line or the end of the text follows them. Each
	// host has three: its own, its name's and its guests'.
	if n := strings.Count(got+"\n", shared+"\n"); n != 6 || strings.Contains(got, "LocalCommand") {
		t.Errorf("Config ends %d blocks by %q, want all six, with no LocalCommand:\n%s", n, shared, got)
	}
}

func TestConfigReachesMainByTheServersName(t *testing.T) {
	t.Parallel()
	got := sshcfg.Config(inputs())
	want := "Host srv\n    HostName main.srv\n    ProxyJump host.srv\n    Port 22\n    User root\n" + identity + shared
	if !strings.Contains(got, want) {
		t.Errorf("Config lacks the server name's block %q:\n%s", want, got)
	}
	// ssh's jump reads host.srv by its originalhost, so the Match names host.srv and never srv.
	if strings.Contains(got, "originalhost srv ") {
		t.Errorf("Config matches the server's name to the tailnet:\n%s", got)
	}
}

// host.srv matches *.srv too, and ssh keeps a setting's first value. So the host's block comes
// first, with its own port and no jump: ssh would jump through the host to reach it otherwise.
func TestConfigPutsTheHostFirstWithNoJump(t *testing.T) {
	t.Parallel()
	in := inputs()
	in.Hosts[0].Port = 2222
	got := sshcfg.Config(in)
	host, name, guests := strings.Index(got, "Host host.srv\n"), strings.Index(got, "Host srv\n"),
		strings.Index(got, "Host *.srv\n")
	if host < 0 || name < host || guests < name {
		t.Fatalf("Config does not order host.srv, srv, *.srv:\n%s", got)
	}
	block := got[host:name]
	if !strings.Contains(block, "    Port 2222\n") || !strings.Contains(block, "    ProxyJump none\n") {
		t.Errorf("host.srv's block lacks its port or ProxyJump none:\n%s", block)
	}
}

// ssh reads the hosts' lines in order, so the agent's start comes ahead of each. It names every name
// of ws's servers and no other host, whose ssh would start gpg's agent for nothing.
func TestConfigStartsTheAgentFirstForTheServersAlone(t *testing.T) {
	t.Parallel()
	in := inputs()
	in.Hosts = append(in.Hosts, sshcfg.Host{Name: "lab", Fallback: "203.0.113.7", Port: 22023})
	got := sshcfg.Config(in)
	want := "Match originalhost host.lab,lab,*.lab,host.srv,srv,*.srv exec \"/bin/agent --start\"\n\n"
	if at := strings.Index(got, want); at < 0 || at > strings.Index(got, "HostName") || strings.Count(got, "--start") != 1 {
		t.Errorf("Config does not start the agent once, before the hosts, by %q:\n%s", want, got)
	}
	in.Hosts = nil
	if got := sshcfg.Config(in); strings.Contains(got, "Match originalhost") {
		t.Errorf("Config of no host starts the agent:\n%s", got)
	}
}

// %C takes in the address, the port and the jump, so the wait's Match comes below each block. It drops
// the shell's own words, and no end of the command's stops ssh.
func TestConfigEndsByTheWaitForTheServersAlone(t *testing.T) {
	t.Parallel()
	in := inputs()
	in.Hosts = append(in.Hosts, sshcfg.Host{Name: "lab", Fallback: "203.0.113.7", Port: 22023})
	got := sshcfg.Config(in)
	want := "\nMatch originalhost host.lab,lab,*.lab,host.srv,srv,*.srv exec \"exec 2>/dev/null; /bin/await %C $PPID; true\"\n"
	if !strings.HasSuffix(got, want) || strings.Count(got, "/bin/await") != 1 {
		t.Errorf("Config does not end by %q:\n%s", want, got)
	}
	in.Hosts = nil
	if got := sshcfg.Config(in); strings.Contains(got, "/bin/await") {
		t.Errorf("Config of no host waits:\n%s", got)
	}
}

// ssh lowers a name's case only once it has read its config, so capitals would give the wait's %C
// another value than ControlPath's.
func TestConfigLowersTheAddress(t *testing.T) {
	t.Parallel()
	in := inputs()
	in.Hosts[0].Fallback = "Box.Example.com"
	if got := sshcfg.Config(in); !strings.Contains(got, "    HostName box.example.com\n") {
		t.Errorf("Config keeps the address's capitals:\n%s", got)
	}
}

func TestHostOfNamesTheHost(t *testing.T) {
	t.Parallel()
	if got := sshcfg.HostOf("srv"); got != "host.srv" {
		t.Errorf("HostOf(srv) = %q, want host.srv", got)
	}
}
