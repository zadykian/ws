// Package vpntest makes a VPN's client profile for the tests, anew at each run. It holds a CA, a
// client's key and certificate in a .p12, and a .sswan.
package vpntest

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"math/big"
	"testing"
	"time"

	"software.sslmate.com/src/go-pkcs12"
)

// Password is the fixture's .p12 password, plainly made up.
const Password = "fixture-p12-password"

// Sswan is the fixture's .sswan, with the address alone, as ikev2setup.sh writes it.
const Sswan = `{"uuid": "fixture", "name": "fixture", "type": "ikev2-cert", "remote": {"addr": "198.51.100.7"}}`

// Inputs is a fixture's profile: the .p12 under Password, which holds the client's key and
// certificate and the CA, and the CA itself.
type Inputs struct {
	P12 []byte
	CA  *x509.Certificate
}

// New makes a CA named "fixture CA" and a client named "fixture client" under it.
func New(t testing.TB) Inputs {
	t.Helper()
	caKey := key(t)
	ca := cert(t, &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "fixture CA"},
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign}, nil, caKey, caKey)
	clientKey := key(t)
	client := cert(t, &x509.Certificate{SerialNumber: big.NewInt(2), Subject: pkix.Name{CommonName: "fixture client"},
		KeyUsage: x509.KeyUsageDigitalSignature}, ca, clientKey, caKey)
	p12, err := pkcs12.Modern.Encode(clientKey, client, []*x509.Certificate{ca}, Password)
	if err != nil {
		t.Fatal(err)
	}
	return Inputs{P12: p12, CA: ca}
}

func key(t testing.TB) *ecdsa.PrivateKey {
	t.Helper()
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

// cert signs tmpl by signer, under parent's name, or its own where parent is nil.
func cert(t testing.TB, tmpl, parent *x509.Certificate, k, signer *ecdsa.PrivateKey) *x509.Certificate {
	t.Helper()
	tmpl.NotBefore = time.Now().Add(-time.Hour)
	tmpl.NotAfter = time.Now().Add(time.Hour)
	if parent == nil {
		parent = tmpl
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, parent, &k.PublicKey, signer)
	if err != nil {
		t.Fatal(err)
	}
	c, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	return c
}
