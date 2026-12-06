package tailscale_test

import (
	"errors"
	"net/netip"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/internal/tailnet"
	"github.com/zadykian/ws/macos/internal/tscli/tsclitest"
	"github.com/zadykian/ws/macos/roles/tailscale"
)

// peer is a node as status --json lists it, with the fields that ws reads. The addresses are from
// the documentation's and the tailnet's own ranges, made up.
func peer(host string, tags []string, online bool, ips []string, path string) tailnet.Peer {
	return tailnet.Peer{HostName: host, Tags: tags, Online: online, TailscaleIPs: ips, CurAddr: path}
}

var (
	tagged   = []string{tailnet.HostTag}
	hostAddr = []string{"100.64.0.7", "fd7a:115c:a1e0::7"}
)

const direct = "198.51.100.7:41641"

// statusOf reads the status that the app prints for peers, keyed by a node key of each.
func statusOf(t *testing.T, peers ...tailnet.Peer) tailscale.Status {
	s := tailnet.Status{BackendState: tailnet.Running, Peer: map[string]tailnet.Peer{}}
	for i, p := range peers {
		s.Peer["nodekey:"+string(rune('a'+i))] = p
	}
	m := effecttest.NewMachine()
	m.Results[tsclitest.Line("status", "--json")] = effecttest.Result{Out: tsclitest.StatusJSON(s)}
	return tailscale.Read(t.Context(), m)
}

func TestHostGivesTheFirstIPv4OfATaggedNodeOfThatName(t *testing.T) {
	s := statusOf(t, peer("ws", tagged, true, hostAddr, direct))
	n, ok := s.Host("ws")
	if !ok || n.Addr != netip.MustParseAddr("100.64.0.7") || n.Link != tailscale.Direct {
		t.Errorf("Host(ws) = %+v, %v; want 100.64.0.7, direct", n, ok)
	}
}

func TestHostFoldsTheCaseOfTheName(t *testing.T) {
	s := statusOf(t, peer("WS", tagged, true, hostAddr, direct))
	if _, ok := s.Host("ws"); !ok {
		t.Error("Host(ws) finds no node called WS")
	}
}

func TestHostTakesNoUntaggedNodeNorAnotherTag(t *testing.T) {
	s := statusOf(t,
		peer("ws", nil, true, hostAddr, direct),
		peer("ws", []string{"tag:other"}, true, []string{"100.64.0.8"}, direct))
	if n, ok := s.Host("ws"); ok {
		t.Errorf("Host(ws) = %+v; want none, as no node of the name is a ws host", n)
	}
}

func TestHostTakesTheOnlineNodeOfTwoWithOneName(t *testing.T) {
	s := statusOf(t,
		peer("ws", tagged, false, []string{"100.64.0.5"}, ""),
		peer("ws", tagged, true, []string{"100.64.0.9"}, ""))
	n, ok := s.Host("ws")
	if !ok || n.Addr != netip.MustParseAddr("100.64.0.9") || n.Link != tailscale.Relayed {
		t.Errorf("Host(ws) = %+v, %v; want the online node, relayed", n, ok)
	}
}

func TestHostGivesAnOfflineNodesAddressWithTheLinkOffline(t *testing.T) {
	s := statusOf(t, peer("ws", tagged, false, hostAddr, ""))
	n, ok := s.Host("ws")
	if !ok || n.Addr != netip.MustParseAddr("100.64.0.7") || n.Link != tailscale.Offline {
		t.Errorf("Host(ws) = %+v, %v; want the address, offline", n, ok)
	}
}

func TestHostOfTwoOfflineNodesTakesTheLowerAddress(t *testing.T) {
	s := statusOf(t,
		peer("ws", tagged, false, []string{"100.64.0.9"}, ""),
		peer("ws", tagged, false, []string{"100.64.0.5"}, ""))
	if n, _ := s.Host("ws"); n.Addr != netip.MustParseAddr("100.64.0.5") {
		t.Errorf("Host(ws) = %+v; want 100.64.0.5, so that the text of ssh's file stays", n)
	}
}

func TestHostSkipsANodeWithNoIPv4(t *testing.T) {
	s := statusOf(t, peer("ws", tagged, true, []string{"fd7a:115c:a1e0::7"}, direct))
	if n, ok := s.Host("ws"); ok {
		t.Errorf("Host(ws) = %+v; want none, as ssh's file takes an IPv4 address", n)
	}
}

func TestReadGivesNoHostWhereTheAppFailsOrPrintsNoJSON(t *testing.T) {
	for name, r := range map[string]effecttest.Result{
		"exit":      {Err: errors.New("exit status 1")},
		"not JSON":  {Out: []byte("the extension is not allowed")},
		"empty":     {},
		"no peers":  {Out: tsclitest.StatusJSON(tailnet.Status{BackendState: "NeedsLogin"})},
		"a bad IP":  {Out: tsclitest.StatusJSON(tailnet.Status{Peer: map[string]tailnet.Peer{"k": peer("ws", tagged, true, []string{"not-an-address"}, direct)}})},
		"a bad tag": {Out: []byte(`{"Peer":{"k":{"HostName":"ws","Tags":"tag:ws-host","TailscaleIPs":["100.64.0.7"]}}}`)},
	} {
		m := effecttest.NewMachine()
		m.Results[tsclitest.Line("status", "--json")] = r
		if n, ok := tailscale.Read(t.Context(), m).Host("ws"); ok {
			t.Errorf("%s: Host(ws) = %+v; want none", name, n)
		}
	}
}

func TestLinkNamesTheState(t *testing.T) {
	for l, want := range map[tailscale.Link]string{tailscale.Offline: "offline", tailscale.Direct: "direct", tailscale.Relayed: "relayed"} {
		if l.String() != want {
			t.Errorf("Link %d = %q; want %q", l, l.String(), want)
		}
	}
}

func TestReadRunsTheCommandLineAsTheUserAlone(t *testing.T) {
	m := effecttest.NewMachine()
	m.Results[tsclitest.Line("status", "--json")] = effecttest.Result{Out: tsclitest.StatusJSON(tailnet.Status{})}
	tailscale.Read(t.Context(), m)
	if len(m.Calls) != 1 || m.Calls[0] != "run "+tsclitest.Line("status", "--json") {
		t.Errorf("calls = %q; want the status alone", m.Calls)
	}
}
