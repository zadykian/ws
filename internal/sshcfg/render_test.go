package sshcfg_test

import (
	"net/netip"
	"strings"
	"testing"

	"github.com/zadykian/ws/internal/sshcfg"
)

func inputs() sshcfg.Inputs {
	return sshcfg.Inputs{
		Hosts:    []sshcfg.Host{{Name: "ws", Tailnet: netip.MustParseAddr("100.64.0.7"), Fallback: "ws.local", Port: 22}},
		Patterns: "UseKeychain", IdentityPub: "~/.ssh/k.pub", IdentityAgent: "~/.ssh/a.sock",
	}
}

const identity = "    IdentityFile ~/.ssh/k.pub\n    IdentitiesOnly yes\n    IdentityAgent \"~/.ssh/a.sock\"\n"

func TestConfigTriesTheTailnetFirstAndFallsBackToTheNameOnTheLAN(t *testing.T) {
	got := sshcfg.Config(inputs())
	// The Match line comes first: ssh keeps the first value of a setting, so it beats Host's.
	want := "Match originalhost ws exec \"nc -z -G 1 100.64.0.7 22\"\n    HostName 100.64.0.7\n    Port 22\n" +
		"Host ws\n    HostName ws.local\n    Port 22\n    User root\n    HostKeyAlias ws\n" + identity +
		"    ServerAliveInterval 30\n"
	if !strings.Contains(got, want) {
		t.Errorf("Config lacks the host's two blocks:\n%s", got)
	}
	if !strings.Contains(got, "IgnoreUnknown UseKeychain\n") {
		t.Errorf("Config lacks IgnoreUnknown:\n%s", got)
	}
}

func TestConfigWithNoTailnetNodeHoldsTheFallbackAlone(t *testing.T) {
	in := inputs()
	in.Hosts[0].Tailnet = netip.Addr{}
	got := sshcfg.Config(in)
	if strings.Contains(got, "Match") || strings.Contains(got, "100.64") || !strings.Contains(got, "Host ws\n    HostName ws.local\n") {
		t.Errorf("Config holds a Match or an address, or lacks the fallback:\n%s", got)
	}
}

func TestConfigFallsBackToACloudVMsNameAndPort(t *testing.T) {
	in := inputs()
	in.Hosts[0] = sshcfg.Host{Name: "box", Fallback: "box.example.com", Port: 2222}
	got := sshcfg.Config(in)
	if want := "Host box\n    HostName box.example.com\n    Port 2222\n    User root\n"; !strings.Contains(got, want) {
		t.Errorf("Config lacks %q:\n%s", want, got)
	}
}

func TestConfigReachesAGuestThroughItsHostByOnePattern(t *testing.T) {
	got := sshcfg.Config(inputs())
	want := "Host *.ws\n    ProxyJump ws\n    Port 22\n    User root\n" + identity + "    ServerAliveInterval 30\n"
	if !strings.Contains(got, want) {
		t.Errorf("Config lacks the guests' block %q:\n%s", want, got)
	}
	// ssh_config gives HostKeyAlias no tokens, so a guest's key stays under its name as typed.
	if strings.Count(got, "HostKeyAlias") != 1 {
		t.Errorf("Config holds a HostKeyAlias beside the host's:\n%s", got)
	}
	if strings.Index(got, "Host *.ws\n") < strings.Index(got, "Host ws\n") {
		t.Errorf("Config puts the guests before the host:\n%s", got)
	}
}

func TestConfigCldTabs(t *testing.T) {
	in := inputs()
	in.CldTabs = true
	got := sshcfg.Config(in)
	i := strings.Index(got, "    PermitLocalCommand yes\n    LocalCommand [ \"$TERM_PROGRAM\" != ghostty ]")
	if i < 0 || i > strings.Index(got, "Host *.ws\n") {
		t.Errorf("Config lacks cld's lines in the host's block:\n%s", got)
	}
}

func TestConfigTwoHostsInNameOrder(t *testing.T) {
	in := inputs()
	in.CldTabs = true
	in.Hosts = []sshcfg.Host{
		{Name: "ws", Tailnet: netip.MustParseAddr("100.64.0.7"), Fallback: "ws.local", Port: 22},
		{Name: "lab", Fallback: "lab.local", Port: 22},
	}
	got := sshcfg.Config(in)
	lab, ws := strings.Index(got, "\nHost lab\n"), strings.Index(got, "\nHost ws\n")
	if lab < 0 || ws < lab {
		t.Fatalf("Config does not put lab before ws:\n%s", got)
	}
	for _, want := range []string{
		"Host lab\n    HostName lab.local\n    Port 22\n    User root\n    HostKeyAlias lab\n",
		"Host *.lab\n    ProxyJump lab\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("Config lacks %q:\n%s", want, got)
		}
	}
	if n := strings.Count(got, "PermitLocalCommand yes"); n != 2 {
		t.Errorf("Config holds cld's lines %d times, want once a host:\n%s", n, got)
	}
}
