package daemon

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"sync"
	"testing"
	"time"
)

// upstreamNames are the names that the test's upstream answers for, by a certificate of its own CA.
var upstreamNames = []string{
	"api.github.com", "github.com", "gist.github.com", "uploads.github.com", "codeload.github.com",
	"raw.githubusercontent.com", "productionresultssa3.blob.core.windows.net", "git.example.org",
}

// call is what the upstream received of one call.
type call struct {
	host, path, query, auth, body string
}

// upstream is a TLS server that stands for every upstream, and the calls it took.
type upstream struct {
	srv   *httptest.Server
	roots *x509.CertPool
	// app is GitHub's side of the App, whose calls no entry of calls holds.
	app    *fakeApp
	mu     sync.Mutex
	calls  []call
	dialed []string
}

// newUpstream starts an upstream whose answer to each call is answer's.
func newUpstream(t *testing.T, answer http.HandlerFunc) *upstream {
	caKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	ca := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "git proxy test CA"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), IsCA: true,
		KeyUsage: x509.KeyUsageCertSign, BasicConstraintsValid: true}
	caDER, err := x509.CreateCertificate(rand.Reader, ca, ca, &caKey.PublicKey, caKey)
	if err != nil {
		t.Fatal(err)
	}
	caCert, err := x509.ParseCertificate(caDER)
	if err != nil {
		t.Fatal(err)
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	leaf := &x509.Certificate{SerialNumber: big.NewInt(2), DNSNames: upstreamNames,
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, KeyUsage: x509.KeyUsageDigitalSignature}
	der, err := x509.CreateCertificate(rand.Reader, leaf, caCert, &key.PublicKey, caKey)
	if err != nil {
		t.Fatal(err)
	}
	u := &upstream{roots: x509.NewCertPool(), app: &fakeApp{installations: []int64{7}, expires: time.Now().Add(time.Hour)}}
	u.roots.AddCert(caCert)
	u.srv = httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if u.app.serve(w, r) {
			return
		}
		body := make([]byte, 64)
		n, _ := r.Body.Read(body)
		u.mu.Lock()
		u.calls = append(u.calls, call{r.Host, r.URL.Path, r.URL.RawQuery, r.Header.Get("Authorization"), string(body[:n])})
		u.mu.Unlock()
		answer(w, r)
	}))
	u.srv.TLS = &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}, MinVersion: tls.VersionTLS12}
	u.srv.StartTLS()
	t.Cleanup(u.srv.Close)
	return u
}

// transport is the git proxy's client to the upstream: each name resolves to addr, and each dial
// that the guard lets through reaches the upstream.
func (u *upstream) transport(addr string) http.RoundTripper {
	d := Dialer{
		Resolve: func(context.Context, string) ([]netip.Addr, error) {
			return []netip.Addr{netip.MustParseAddr(addr)}, nil
		},
		Dial: func(ctx context.Context, network, address string) (net.Conn, error) {
			u.mu.Lock()
			u.dialed = append(u.dialed, address)
			u.mu.Unlock()
			return (&net.Dialer{}).DialContext(ctx, network, u.srv.Listener.Addr().String())
		},
	}
	return Transport(d, u.roots)
}
