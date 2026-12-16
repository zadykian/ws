package daemon

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"testing"

	"github.com/zadykian/ws/ubuntu/values"
)

// A loopback, private or mapped address is refused, each of values.PrivateRanges among them, and a
// floor of Allow passes but for loopback. So is one that embeds such an IPv4 address: NAT64's, under
// its two /96 prefixes, an IPv4-compatible one and a 6to4 one. A public one under NAT64 passes.
func TestRefused(t *testing.T) {
	t.Parallel()
	floor := []netip.Prefix{netip.MustParsePrefix("10.20.0.0/16"), netip.MustParsePrefix("127.0.0.0/8")}
	cases := []struct {
		addr    string
		allow   []netip.Prefix
		refused bool
	}{
		{"127.0.0.1", nil, true},
		{"127.0.0.53", nil, true},
		{"::1", nil, true},
		{"::ffff:127.0.0.1", nil, true},
		{"::ffff:10.1.2.3", nil, true},
		{"0.0.0.0", nil, true},
		{"::", nil, true},
		{"fd00::1", nil, true},
		{"fe80::1%eth0", nil, true},
		{"ff02::1", nil, true},
		{"100.64.0.1", nil, true},
		{"140.82.112.6", nil, false},
		{"2606:50c0:8000::153", nil, false},
		{"::ffff:140.82.112.6", nil, false},
		{"64:ff9b::a9fe:a9fe", nil, true},
		{"64:ff9b::7f00:1", nil, true},
		{"64:ff9b::ffff:ffff", nil, true},
		{"64:ff9b:1::a00:1", nil, true},
		{"64:ff9b:1::c0a8:101", nil, true},
		{"::a9fe:a9fe", nil, true},
		{"::7f00:1", nil, true},
		{"2002:a9fe:a9fe::1", nil, true},
		{"2002:7f00:1::1", nil, true},
		{"64:ff9b::8c52:7006", nil, false},
		{"64:ff9b:1::8c52:7006", nil, false},
		{"64:ff9b::a14:304", floor, true},
		{"10.20.3.4", floor, false},
		{"10.21.3.4", floor, true},
		{"127.0.0.1", floor, true},
	}
	for _, r := range values.PrivateRanges {
		cases = append(cases, struct {
			addr    string
			allow   []netip.Prefix
			refused bool
		}{netip.MustParsePrefix(r).Addr().String(), nil, true})
	}
	for _, c := range cases {
		if got := (Dialer{Allow: c.allow}).Refused(netip.MustParseAddr(c.addr)); got != c.refused {
			t.Errorf("Refused(%s) with %v = %v, want %v", c.addr, c.allow, got, c.refused)
		}
	}
}

// fakeDialer resolves each name to addrs, and records each dial.
func fakeDialer(addrs ...string) (*Dialer, *[]string) {
	var dialed []string
	d := &Dialer{
		Resolve: func(_ context.Context, _ string) ([]netip.Addr, error) {
			var all []netip.Addr
			for _, a := range addrs {
				all = append(all, netip.MustParseAddr(a))
			}
			return all, nil
		},
		Dial: func(_ context.Context, _, address string) (net.Conn, error) {
			dialed = append(dialed, address)
			c, _ := net.Pipe()
			return c, nil
		},
	}
	return d, &dialed
}

// A name that resolves to denied addresses alone gets no dial; one that resolves to a public one
// too is dialed there, at the address checked.
func TestDialContext(t *testing.T) {
	t.Parallel()
	cases := []struct {
		address string
		addrs   []string
		want    string
	}{
		{"api.github.com:443", []string{"127.0.0.1"}, ""},
		{"api.github.com:443", []string{"::ffff:192.168.1.1", "fd00::1"}, ""},
		{"api.github.com:443", []string{"10.0.0.1", "140.82.112.6"}, "140.82.112.6:443"},
		{"api.github.com:443", []string{"::ffff:140.82.112.6"}, "140.82.112.6:443"},
		{"127.0.0.1:443", []string{"140.82.112.6"}, ""},
		{"[::ffff:7f00:1]:443", []string{"140.82.112.6"}, ""},
	}
	for _, c := range cases {
		d, dialed := fakeDialer(c.addrs...)
		conn, err := d.DialContext(context.Background(), "tcp", c.address)
		if conn != nil {
			_ = conn.Close()
		}
		switch {
		case c.want == "" && (!errors.Is(err, ErrDenied) || len(*dialed) > 0):
			t.Errorf("%s by %v: err %v, dialed %v; want ErrDenied and no dial", c.address, c.addrs, err, *dialed)
		case c.want != "" && (err != nil || len(*dialed) != 1 || (*dialed)[0] != c.want):
			t.Errorf("%s by %v: err %v, dialed %v; want %s", c.address, c.addrs, err, *dialed, c.want)
		}
	}
}
