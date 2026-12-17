package caddy

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"math/big"
	"net"
	"net/netip"
	"strings"
	"testing"
	"time"
)

const zone = "box.example.com"

var now = time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)

// serve answers TLS on loopback with a certificate of names that ends at end, and gives the name
// that each client asked for. With no names it holds none, as a Caddy that obtained none.
func serve(t *testing.T, end time.Time, names ...string) (netip.AddrPort, <-chan string) {
	t.Helper()
	asked := make(chan string, 1)
	config := &tls.Config{MinVersion: tls.VersionTLS12}
	if len(names) > 0 {
		key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		cert := &x509.Certificate{SerialNumber: big.NewInt(1), DNSNames: names, NotBefore: now.AddDate(0, -3, 0), NotAfter: end}
		der, err := x509.CreateCertificate(rand.Reader, cert, cert, key.Public(), key)
		if err != nil {
			t.Fatal(err)
		}
		config.Certificates = []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}
	}
	config.GetConfigForClient = func(hello *tls.ClientHelloInfo) (*tls.Config, error) {
		asked <- hello.ServerName
		return nil, nil
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		_ = tls.Server(conn, config).HandshakeContext(t.Context())
		_ = conn.Close()
	}()
	return netip.MustParseAddrPort(ln.Addr().String()), asked
}

func TestCheckReadsTheCertificateThatCaddyServes(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		names []string
		end   time.Time
		want  []string
	}{
		"a certificate of the zone": {[]string{"*." + zone}, now.AddDate(0, 0, 11), nil},
		"no certificate":            {nil, now, []string{"no certificate of *.box.example.com at 127.0.0.1:"}},
		"another host's": {[]string{"*.lab.example.com"}, now.AddDate(0, 0, 30),
			[]string{`is of ["*.lab.example.com"], not ["*.box.example.com"]`}},
		"a name beside the zone's": {[]string{"*." + zone, "example.com"}, now.AddDate(0, 0, 30), []string{`"example.com"], not`}},
		"a renewal that fails": {[]string{"*." + zone}, now.AddDate(0, 0, 9),
			[]string{"the certificate of *.box.example.com ends on 2030-01-10, in under 10 days"}},
		"both": {[]string{"box.example.com"}, now.AddDate(0, 0, -1), []string{"not", "ends on 2029-12-31"}},
	} {
		at, asked := serve(t, tc.end, tc.names...)
		got := Check(t.Context(), zone, at, now, 5*time.Second)
		if len(got) != len(tc.want) {
			t.Errorf("%s: problems %q, want %d", name, got, len(tc.want))
			continue
		}
		for i, want := range tc.want {
			if !strings.Contains(got[i], want) {
				t.Errorf("%s: problem %q lacks %q", name, got[i], want)
			}
		}
		if sni := <-asked; sni != Probe+"."+zone {
			t.Errorf("%s: asked for %q, want a name under the zone", name, sni)
		}
	}
}

// A Caddy that is down gives no certificate.
func TestCheckSaysWhereNothingListens(t *testing.T) {
	t.Parallel()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	at := netip.MustParseAddrPort(ln.Addr().String())
	if err := ln.Close(); err != nil {
		t.Fatal(err)
	}
	if got := Check(t.Context(), zone, at, now, 5*time.Second); len(got) != 1 || !strings.Contains(got[0], "no certificate of *."+zone) {
		t.Errorf("problems %q, want no certificate", got)
	}
}
