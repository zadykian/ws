package tailscale_test

import (
	"errors"
	"net/netip"
	"slices"
	"testing"
	"time"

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
	t.Parallel()
	s := statusOf(t, peer("srv", tagged, true, hostAddr, direct))
	n, ok := s.Host("srv")
	if !ok || n.Addr != netip.MustParseAddr("100.64.0.7") || n.Link != tailscale.Direct {
		t.Errorf("Host(srv) = %+v, %v; want 100.64.0.7, direct", n, ok)
	}
}

func TestHostFoldsTheCaseOfTheName(t *testing.T) {
	t.Parallel()
	s := statusOf(t, peer("SRV", tagged, true, hostAddr, direct))
	if _, ok := s.Host("srv"); !ok {
		t.Error("Host(srv) finds no node called SRV")
	}
}

func TestHostTakesNoUntaggedNodeNorAnotherTag(t *testing.T) {
	t.Parallel()
	s := statusOf(t,
		peer("srv", nil, true, hostAddr, direct),
		peer("srv", []string{"tag:other"}, true, []string{"100.64.0.8"}, direct))
	if n, ok := s.Host("srv"); ok {
		t.Errorf("Host(srv) = %+v; want none, as no node of the name is a ws host", n)
	}
}

func TestHostTakesTheOnlineNodeOfTwoWithOneName(t *testing.T) {
	t.Parallel()
	s := statusOf(t,
		peer("srv", tagged, false, []string{"100.64.0.5"}, ""),
		peer("srv", tagged, true, []string{"100.64.0.9"}, ""))
	n, ok := s.Host("srv")
	if !ok || n.Addr != netip.MustParseAddr("100.64.0.9") || n.Link != tailscale.Relayed {
		t.Errorf("Host(srv) = %+v, %v; want the online node, relayed", n, ok)
	}
}

func TestHostGivesAnOfflineNodesAddressWithTheLinkOffline(t *testing.T) {
	t.Parallel()
	s := statusOf(t, peer("srv", tagged, false, hostAddr, ""))
	n, ok := s.Host("srv")
	if !ok || n.Addr != netip.MustParseAddr("100.64.0.7") || n.Link != tailscale.Offline {
		t.Errorf("Host(srv) = %+v, %v; want the address, offline", n, ok)
	}
}

// seen is a node that was last seen at the day of the month in December 2026.
func seen(p tailnet.Peer, day int) tailnet.Peer {
	p.LastSeen = time.Date(2026, time.December, day, 12, 0, 0, 0, time.UTC)
	return p
}

func TestHostOfTwoOfflineNodesTakesTheOneSeenLast(t *testing.T) {
	t.Parallel()
	s := statusOf(t,
		seen(peer("srv", tagged, false, []string{"100.64.0.5"}, ""), 1),
		seen(peer("srv", tagged, false, []string{"100.64.0.9"}, ""), 5))
	if n, _ := s.Host("srv"); n.Addr != netip.MustParseAddr("100.64.0.9") {
		t.Errorf("Host(srv) = %+v; want 100.64.0.9, the node seen last, not the lower address", n)
	}
}

func TestHostOfTwoOfflineNodesTakesTheLowerAddressWhereNoneOrBothTieOnLastSeen(t *testing.T) {
	t.Parallel()
	for name, nodes := range map[string][]tailnet.Peer{
		"no last seen": {
			peer("srv", tagged, false, []string{"100.64.0.9"}, ""), peer("srv", tagged, false, []string{"100.64.0.5"}, "")},
		"the same": {
			seen(peer("srv", tagged, false, []string{"100.64.0.9"}, ""), 3), seen(peer("srv", tagged, false, []string{"100.64.0.5"}, ""), 3)},
	} {
		if n, _ := statusOf(t, nodes...).Host("srv"); n.Addr != netip.MustParseAddr("100.64.0.5") {
			t.Errorf("%s: Host(srv) = %+v; want 100.64.0.5, so that the text of ssh's file stays", name, n)
		}
	}
}

// A node with no last seen was never seen, so a dated one is the later of the two.
func TestHostOfTwoOfflineNodesTakesADatedOneOverNone(t *testing.T) {
	t.Parallel()
	s := statusOf(t,
		peer("srv", tagged, false, []string{"100.64.0.5"}, ""),
		seen(peer("srv", tagged, false, []string{"100.64.0.9"}, ""), 2))
	if n, _ := s.Host("srv"); n.Addr != netip.MustParseAddr("100.64.0.9") {
		t.Errorf("Host(srv) = %+v; want 100.64.0.9, the only one that was seen", n)
	}
}

func TestHostTakesAnOnlineNodeOverOneSeenLater(t *testing.T) {
	t.Parallel()
	s := statusOf(t,
		seen(peer("srv", tagged, false, []string{"100.64.0.5"}, ""), 9),
		peer("srv", tagged, true, []string{"100.64.0.9"}, direct))
	if n, _ := s.Host("srv"); n.Addr != netip.MustParseAddr("100.64.0.9") {
		t.Errorf("Host(srv) = %+v; want the online node", n)
	}
}

// LastSeen ranks offline nodes alone: Tailscale lists it for an offline node.
func TestHostOfTwoOnlineNodesTakesTheLowerAddressWhateverTheirLastSeen(t *testing.T) {
	t.Parallel()
	s := statusOf(t,
		seen(peer("srv", tagged, true, []string{"100.64.0.9"}, direct), 9),
		seen(peer("srv", tagged, true, []string{"100.64.0.5"}, direct), 1))
	if n, _ := s.Host("srv"); n.Addr != netip.MustParseAddr("100.64.0.5") {
		t.Errorf("Host(srv) = %+v; want 100.64.0.5, the lower address of two online nodes", n)
	}
}

func TestHostSkipsANodeWithNoIPv4(t *testing.T) {
	t.Parallel()
	s := statusOf(t, peer("srv", tagged, true, []string{"fd7a:115c:a1e0::7"}, direct))
	if n, ok := s.Host("srv"); ok {
		t.Errorf("Host(srv) = %+v; want none, as ssh's file takes an IPv4 address", n)
	}
}

func TestReadGivesNoHostWhereTheAppFailsOrPrintsNoJSON(t *testing.T) {
	t.Parallel()
	for name, r := range map[string]effecttest.Result{
		"exit":      {Err: errors.New("exit status 1")},
		"not JSON":  {Out: []byte("the extension is not allowed")},
		"empty":     {},
		"no peers":  {Out: tsclitest.StatusJSON(tailnet.Status{BackendState: "NeedsLogin"})},
		"a bad IP":  {Out: tsclitest.StatusJSON(tailnet.Status{Peer: map[string]tailnet.Peer{"k": peer("srv", tagged, true, []string{"not-an-address"}, direct)}})},
		"a bad tag": {Out: []byte(`{"Peer":{"k":{"HostName":"srv","Tags":"tag:ws-host","TailscaleIPs":["100.64.0.7"]}}}`)},
	} {
		m := effecttest.NewMachine()
		m.Results[tsclitest.Line("status", "--json")] = r
		if n, ok := tailscale.Read(t.Context(), m).Host("srv"); ok {
			t.Errorf("%s: Host(srv) = %+v; want none", name, n)
		}
	}
}

func TestLinkNamesTheState(t *testing.T) {
	t.Parallel()
	for l, want := range map[tailscale.Link]string{tailscale.Offline: "offline", tailscale.Direct: "direct", tailscale.Relayed: "relayed"} {
		if l.String() != want {
			t.Errorf("Link %d = %q; want %q", l, l.String(), want)
		}
	}
}

func TestReadRunsTheCommandLineAsTheUserAlone(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Results[tsclitest.Line("status", "--json")] = effecttest.Result{Out: tsclitest.StatusJSON(tailnet.Status{})}
	tailscale.Read(t.Context(), m)
	want := []string{"run sysctl -n kern.hv_vmm_present", "run " + tsclitest.Line("status", "--json")}
	if !slices.Equal(m.Calls, want) {
		t.Errorf("calls = %q; want %q", m.Calls, want)
	}
}

// A VM's app has no extension allowed, so its command line would give no answer for its deadline.
func TestReadOnAVMRunsNoCommandLineAndGivesNoHost(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Results["sysctl -n kern.hv_vmm_present"] = effecttest.Result{Out: []byte("1\n")}
	m.Results[tsclitest.Line("status", "--json")] = effecttest.Result{Out: tsclitest.StatusJSON(tailnet.Status{
		Peer: map[string]tailnet.Peer{"k": peer("srv", tagged, true, hostAddr, direct)}})}
	if n, ok := tailscale.Read(t.Context(), m).Host("srv"); ok || !slices.Equal(m.Calls, []string{"run sysctl -n kern.hv_vmm_present"}) {
		t.Errorf("Host(srv) = %+v, %v with calls %q; want none and the sysctl alone", n, ok, m.Calls)
	}
}
