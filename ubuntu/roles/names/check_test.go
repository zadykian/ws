package names

import (
	"encoding/binary"
	"net"
	"net/netip"
	"strings"
	"testing"
	"time"
)

const (
	typeA    = 1
	typeAAAA = 28

	rcodeRefused = 5
)

// reply is a stand-in server's answer: its rcode and addresses, or none at all where drop is set.
// It sets RA, as dnsmasq does, but where bare is set.
type reply struct {
	rcode byte
	addrs []netip.Addr
	drop  bool
	bare  bool
}

// answers gives the reply to a query by its name, lower case and absolute, and its type.
type answers func(name string, qtype uint16) reply

// dnsmasq answers as ws-names.service does for the host box at 10.99.2.1. It gives an A in the zone,
// an empty answer to the zone's other queries, and a refusal outside it.
func dnsmasq(name string, qtype uint16) reply {
	if name != "box.internal." && !strings.HasSuffix(name, ".box.internal.") {
		return reply{rcode: rcodeRefused}
	}
	if qtype == typeA {
		return reply{addrs: []netip.Addr{netip.MustParseAddr("10.99.2.1")}}
	}
	return reply{}
}

// serve runs a UDP DNS server on the loopback that answers each query by a, until the test ends.
func serve(t *testing.T, a answers) netip.AddrPort {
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
			if out := answer(buf[:n], a); out != nil {
				_, _ = conn.WriteTo(out, from) // a lost reply is the resolver's timeout
			}
		}
	}()
	return netip.MustParseAddrPort(conn.LocalAddr().String())
}

// answer builds the reply to one query: its header, its question, and an A or AAAA record for each
// address. It sets RA where the reply is not bare, and AA never.
func answer(q []byte, a answers) []byte {
	if len(q) < 12 {
		return nil
	}
	var labels []string
	end := 12
	for end < len(q) && q[end] != 0 {
		labels = append(labels, string(q[end+1:end+1+int(q[end])]))
		end += 1 + int(q[end])
	}
	end += 5
	if end > len(q) {
		return nil
	}
	qtype := binary.BigEndian.Uint16(q[end-4:])
	r := a(strings.ToLower(strings.Join(labels, ".")+"."), qtype)
	if r.drop {
		return nil
	}
	out := append([]byte{}, q[:2]...)
	count := byte(len(r.addrs)) //nolint:gosec // a stand-in's answer holds a few addresses
	ra := byte(0x80)
	if r.bare {
		ra = 0
	}
	out = append(out, 0x80|q[2]&0x01, ra|r.rcode, 0, 1, 0, count, 0, 0, 0, 0)
	out = append(out, q[12:end]...)
	for _, addr := range r.addrs {
		raw := addr.AsSlice()
		rtype, size := uint16(typeA), byte(4)
		if addr.Is6() {
			rtype, size = typeAAAA, 16
		}
		out = append(out, 0xc0, 12)
		out = binary.BigEndian.AppendUint16(out, rtype)
		out = append(out, 0, 1, 0, 0, 1, 0x2c)
		out = append(out, 0, size)
		out = append(out, raw...)
	}
	return out
}

func check(t *testing.T, a answers) []string {
	t.Helper()
	return Check(t.Context(), "box", netip.MustParseAddr("10.99.2.1"), serve(t, a), 300*time.Millisecond)
}

func TestCheckPassesDnsmasqsAnswers(t *testing.T) {
	t.Parallel()
	if got := check(t, dnsmasq); got != nil {
		t.Errorf("Check = %q, want no problem", got)
	}
}

// Go's resolver gives an empty answer that sets neither AA nor RA as a lame referral, not as not
// found: the check passes it too.
func TestCheckPassesAnEmptyAAAAWithNeitherAANorRA(t *testing.T) {
	t.Parallel()
	bare := func(name string, qtype uint16) reply {
		r := dnsmasq(name, qtype)
		r.bare = qtype == typeAAAA
		return r
	}
	if got := check(t, bare); got != nil {
		t.Errorf("Check = %q, want no problem", got)
	}
}

func TestCheckSaysWhatDiffers(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		a    answers
		want string
	}{
		"another address": {func(name string, qtype uint16) reply {
			if name == "box.internal." && qtype == typeA {
				return reply{addrs: []netip.Addr{netip.MustParseAddr("10.99.2.9")}}
			}
			return dnsmasq(name, qtype)
		}, "the A of box.internal is [10.99.2.9], not 10.99.2.1"},
		"no name under the zone": {func(name string, qtype uint16) reply {
			if name == Probe+".box.internal." {
				return reply{rcode: rcodeRefused}
			}
			return dnsmasq(name, qtype)
		}, "the A of " + Probe + ".box.internal at 127.0.0.1:"},
		"an AAAA": {func(name string, qtype uint16) reply {
			if qtype == typeAAAA && name == "box.internal." {
				return reply{addrs: []netip.Addr{netip.MustParseAddr("fd00::1")}}
			}
			return dnsmasq(name, qtype)
		}, "the AAAA of box.internal is [fd00::1], not empty"},
		"a refused AAAA, as with no --local": {func(name string, qtype uint16) reply {
			if qtype == typeAAAA {
				return reply{rcode: rcodeRefused}
			}
			return dnsmasq(name, qtype)
		}, "server misbehaving, not an empty answer"},
		"a forwarded name": {func(name string, qtype uint16) reply {
			if name == "github.com." {
				return reply{addrs: []netip.Addr{netip.MustParseAddr("140.82.112.3")}}
			}
			return dnsmasq(name, qtype)
		}, "github.com, outside box.internal, gives [140.82.112.3]: the host forwards"},
		"no answer": {func(string, uint16) reply { return reply{drop: true} }, "i/o timeout"},
	} {
		got := check(t, tc.a)
		if !strings.Contains(strings.Join(got, "\n"), tc.want) {
			t.Errorf("%s: Check = %q, want %q", name, got, tc.want)
		}
	}
}
