package sshcfg_test

import (
	"net/netip"
	"strings"
	"testing"

	"github.com/zadykian/ws/internal/sshcfg"
)

func inputs() sshcfg.Inputs {
	return sshcfg.Inputs{
		Hosts:    []sshcfg.Host{{Name: "ws", Tailnet: netip.MustParseAddr("100.64.0.7"), Fallback: "203.0.113.7", Port: 22022}},
		Patterns: "UseKeychain", IdentityPub: "~/.ssh/k.pub", IdentityAgent: "~/.ssh/a.sock",
	}
}

const identity = "    IdentityFile ~/.ssh/k.pub\n    IdentitiesOnly yes\n    IdentityAgent \"~/.ssh/a.sock\"\n"

func TestConfigTriesTheTailnetFirstAndFallsBackToThePublicAddress(t *testing.T) {
	t.Parallel()
	got := sshcfg.Config(inputs())
	// The Match line comes first: ssh keeps the first value of a setting, so it beats Host's.
	want := "Match originalhost host.ws exec \"nc -z -G 1 100.64.0.7 22\"\n    HostName 100.64.0.7\n    Port 22\n" +
		"Host host.ws\n    HostName 203.0.113.7\n    Port 22022\n    User root\n    HostKeyAlias host.ws\n" +
		"    StrictHostKeyChecking yes\n    UserKnownHostsFile ~/.ssh/known_hosts\n    ProxyJump none\n" +
		identity + "    ServerAliveInterval 30\n"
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
	if strings.Contains(got, "Match") || strings.Contains(got, "100.64") || !strings.Contains(got, "Host host.ws\n    HostName 203.0.113.7\n") {
		t.Errorf("Config holds a Match or an address, or lacks the fallback:\n%s", got)
	}
}

func TestConfigFallsBackToACloudVMsNameAndPort(t *testing.T) {
	t.Parallel()
	in := inputs()
	in.Hosts[0] = sshcfg.Host{Name: "box", Fallback: "box.example.com", Port: 2222}
	got := sshcfg.Config(in)
	if want := "Host host.box\n    HostName box.example.com\n    Port 2222\n    User root\n"; !strings.Contains(got, want) {
		t.Errorf("Config lacks %q:\n%s", want, got)
	}
}

func TestConfigReachesAGuestThroughItsHostByOnePattern(t *testing.T) {
	t.Parallel()
	got := sshcfg.Config(inputs())
	want := "Host *.ws\n    ProxyJump host.ws\n    Port 22\n    User root\n" + identity + "    ServerAliveInterval 30\n"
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
	if strings.Index(got, "Host *.ws\n") < strings.Index(got, "Host host.ws\n") {
		t.Errorf("Config puts the guests before the host:\n%s", got)
	}
}

func TestConfigTwoHostsInNameOrder(t *testing.T) {
	t.Parallel()
	in := inputs()
	in.Hosts = []sshcfg.Host{
		{Name: "ws", Tailnet: netip.MustParseAddr("100.64.0.7"), Fallback: "203.0.113.7", Port: 22022},
		{Name: "lab", Fallback: "203.0.113.7", Port: 22023},
	}
	got := sshcfg.Config(in)
	lab, ws := strings.Index(got, "\nHost host.lab\n"), strings.Index(got, "\nHost host.ws\n")
	if lab < 0 || ws < lab {
		t.Fatalf("Config does not put lab before ws:\n%s", got)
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
	// Each block ends at ServerAliveInterval: a blank line or the end of the text follows it. Each
	// host has three: its own, its name's and its guests'.
	if n := strings.Count(got+"\n", "    ServerAliveInterval 30\n\n"); n != 6 || strings.Contains(got, "LocalCommand") {
		t.Errorf("Config ends %d blocks at ServerAliveInterval, want all six, with no LocalCommand:\n%s", n, got)
	}
}

func TestConfigReachesMainByTheServersName(t *testing.T) {
	t.Parallel()
	got := sshcfg.Config(inputs())
	want := "Host ws\n    HostName main.ws\n    ProxyJump host.ws\n    Port 22\n    User root\n" + identity +
		"    ServerAliveInterval 30\n"
	if !strings.Contains(got, want) {
		t.Errorf("Config lacks the server name's block %q:\n%s", want, got)
	}
	// ssh's jump reads host.ws by its originalhost, so the Match names host.ws and never ws.
	if strings.Contains(got, "originalhost ws ") {
		t.Errorf("Config matches the server's name to the tailnet:\n%s", got)
	}
}

// host.ws matches *.ws too, and ssh keeps a setting's first value. So the host's block comes first,
// with its own port and no jump: ssh would jump through the host to reach it otherwise.
func TestConfigPutsTheHostFirstWithNoJump(t *testing.T) {
	t.Parallel()
	in := inputs()
	in.Hosts[0].Port = 2222
	got := sshcfg.Config(in)
	host, name, guests := strings.Index(got, "Host host.ws\n"), strings.Index(got, "Host ws\n"),
		strings.Index(got, "Host *.ws\n")
	if host < 0 || name < host || guests < name {
		t.Fatalf("Config does not order host.ws, ws, *.ws:\n%s", got)
	}
	block := got[host:name]
	if !strings.Contains(block, "    Port 2222\n") || !strings.Contains(block, "    ProxyJump none\n") {
		t.Errorf("host.ws's block lacks its port or ProxyJump none:\n%s", block)
	}
}

func TestHostOfNamesTheHost(t *testing.T) {
	t.Parallel()
	if got := sshcfg.HostOf("ws"); got != "host.ws" {
		t.Errorf("HostOf(ws) = %q, want host.ws", got)
	}
}
