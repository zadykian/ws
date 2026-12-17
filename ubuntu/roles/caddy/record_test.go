package caddy

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// nxdomain is the rcode of a name that does not exist.
const nxdomain = 3

// resolver asks a stand-in DNS server on loopback, which answers the A of name with addrs, and any
// other query with no such name.
func resolver(t *testing.T, name string, addrs ...string) *net.Resolver {
	t.Helper()
	conn, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	go func() {
		buf := make([]byte, 1500)
		for {
			n, from, err := conn.ReadFrom(buf)
			if err != nil {
				return
			}
			_, _ = conn.WriteTo(answer(buf[:n], name, addrs), from) // a lost reply is the resolver's timeout
		}
	}()
	return &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
		var d net.Dialer
		return d.DialContext(ctx, network, conn.LocalAddr().String())
	}}
}

// answer builds the reply to one query: its header, its question, and an A record for each address.
func answer(q []byte, name string, addrs []string) []byte {
	var labels []string
	end := 12
	for q[end] != 0 {
		labels = append(labels, string(q[end+1:end+1+int(q[end])]))
		end += 1 + int(q[end])
	}
	end += 5 // the root's label, the type and the class
	rcode := byte(0)
	if !strings.EqualFold(strings.Join(labels, "."), name) || len(addrs) == 0 {
		rcode, addrs = nxdomain, nil
	}
	count := byte(len(addrs)) //nolint:gosec // a stand-in's answer holds a few addresses
	out := append([]byte{}, q[:2]...)
	out = append(out, 0x81, 0x80|rcode, 0, 1, 0, count, 0, 0, 0, 0)
	out = append(out, q[12:end]...)
	for _, addr := range addrs {
		out = append(out, 0xc0, 12, 0, 1, 0, 1, 0, 0, 1, 0x2c, 0, 4) // the question's name, A, IN, 300 s
		out = append(out, netip.MustParseAddr(addr).AsSlice()...)
	}
	return out
}

func TestCheckRecordWantsTheTailnetAddressAlone(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		addrs []string
		want  string
	}{
		"the host's":           {addrs: []string{"100.64.0.7"}},
		"none":                 {want: "the host's resolver finds no record *.box.example.com, wanted at 100.64.0.7: a restart of Caddy writes it, but a resolver that drops private addresses"},
		"another enrollment's": {[]string{"100.64.0.9"}, "gives 100.64.0.9, not 100.64.0.7: a restart of Caddy"},
		"one beside another's": {[]string{"100.64.0.7", "100.64.0.9"}, "gives [100.64.0.7 100.64.0.9], not 100.64.0.7 alone: delete the others at Cloudflare"},
	} {
		got := CheckRecord(t.Context(), resolver(t, Probe+"."+zone, tc.addrs...), zone, netip.MustParseAddr("100.64.0.7"), 5*time.Second)
		if tc.want == "" && len(got) > 0 || tc.want != "" && (len(got) != 1 || !strings.Contains(got[0], tc.want)) {
			t.Errorf("%s: problems %q, want %q", name, got, tc.want)
		}
	}
}

// The record may be right where the resolver fails, so a restart of Caddy is no advice there.
func TestCheckRecordBlamesAResolverThatFails(t *testing.T) {
	t.Parallel()
	r := &net.Resolver{PreferGo: true, Dial: func(context.Context, string, string) (net.Conn, error) {
		return nil, errors.New("connection refused")
	}}
	got := CheckRecord(t.Context(), r, zone, netip.MustParseAddr("100.64.0.7"), 5*time.Second)
	want := "the host's resolver gave no answer for the record *.box.example.com: "
	if len(got) != 1 || !strings.HasPrefix(got[0], want) || !strings.Contains(got[0], "connection refused") || strings.Contains(got[0], "restart") {
		t.Errorf("problems %q, want one that opens with %q and gives the resolver's error", got, want)
	}
}

func TestTailnetAddrReadsTailscale0(t *testing.T) {
	t.Parallel()
	const eth0 = `{"ifname":"eth0","addr_info":[{"local":"192.0.2.10"}]}`
	for name, tc := range map[string]struct {
		links string
		want  netip.Addr
	}{
		"on the tailnet": {"[" + eth0 + `,{"ifname":"tailscale0","addr_info":[{"local":"100.64.0.7"}]}]`, netip.MustParseAddr("100.64.0.7")},
		"no address":     {"[" + eth0 + `,{"ifname":"tailscale0","addr_info":[]}]`, netip.Addr{}},
		"no interface":   {"[" + eth0 + "]", netip.Addr{}},
	} {
		m := effecttest.NewMachine()
		m.Results["ip -j -4 address show"] = effecttest.Result{Out: []byte(tc.links)}
		if got, err := TailnetAddr(t.Context(), m); err != nil || got != tc.want {
			t.Errorf("%s: TailnetAddr = %v, %v; want %v", name, got, err, tc.want)
		}
	}
	m := effecttest.NewMachine()
	m.Results["ip -j -4 address show"] = effecttest.Result{Out: []byte("no JSON")}
	if _, err := TailnetAddr(t.Context(), m); err == nil {
		t.Error("TailnetAddr read an output that is no JSON, want an error")
	}
}
