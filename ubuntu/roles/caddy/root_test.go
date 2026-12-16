package caddy_test

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"math/big"
	"net"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/engine/core/step"
	"github.com/zadykian/ws/ubuntu/roles/caddy"
)

const (
	openKey = "systemd-creds decrypt --name=caddy-root-key --newline=no " + caddy.KeyPath + " -"
	clearCA = "root rm -rf -- /var/lib/caddy/.local/share/caddy/pki/authorities/ws /var/lib/caddy/.local/share/caddy/certificates/ws"
)

// rootMachine is a host with no root, whose systemd-creds seals by key to a made-up text.
func rootMachine(key string) (*effecttest.Machine, *effecttest.Units) {
	m := effecttest.NewMachine()
	m.Results["systemd-creds encrypt --with-key="+key+" --name=caddy-root-key - -"] = effecttest.Result{Out: []byte("sealed")}
	return m, &effecttest.Units{States: map[string]effect.UnitState{}}
}

// settle plans and applies the root of host once, and returns the headlines.
func settle(t *testing.T, m *effecttest.Machine, u *effecttest.Units, host string) ([]string, error) {
	t.Helper()
	rs, err := caddy.Root(m, u, host)
	if err != nil {
		return nil, err
	}
	var got []string
	for _, r := range rs {
		cs, err := r.Plan(t.Context())
		if err != nil {
			return got, err
		}
		for _, c := range cs {
			got = append(got, step.Headline(c))
			if err := c.Apply(t.Context()); err != nil {
				return got, err
			}
		}
	}
	return got, nil
}

// made is a machine whose root for host stands, its key opening to what the run sealed.
func made(t *testing.T, host string) (*effecttest.Machine, *effecttest.Units) {
	t.Helper()
	m, u := rootMachine("host")
	if _, err := settle(t, m, u, host); err != nil {
		t.Fatal(err)
	}
	opensTo(m, m.Inputs[0])
	return m, u
}

// opensTo makes the sealed key open to key. Each plan takes a copy, as the plan clears the bytes
// it read.
func opensTo(m *effecttest.Machine, key string) {
	m.Results[openKey] = effecttest.Result{Out: []byte(key)}
}

func want(host, key, lone string) string {
	what := "make the root of " + host + ".internal as " + caddy.CertPath + ", its key sealed as " + caddy.KeyPath + " by the key " + key
	if lone != "" {
		what += ", in place of the lone " + lone
	}
	return what + ", and restart caddy.service where it runs"
}

// The root is a P-256 CA for HOST.internal alone, with no IP address, valid for ten years. Its
// key goes on systemd-creds' stdin alone, by the fact tpm's key, and the certificate beside it.
func TestTheRootIsMadeOnceForTheHostsZoneAlone(t *testing.T) {
	t.Parallel()
	for tpm, key := range map[bool]string{false: "host", true: "host+tpm2"} {
		m, u := rootMachine(key)
		if tpm {
			m.Files[kind.TPMDevice] = nil
		}
		got, err := settle(t, m, u, "box")
		if err != nil || !slices.Equal(got, []string{want("box", key, "")}) {
			t.Fatalf("tpm %v: run = %q, %v", tpm, got, err)
		}
		cert, err := caddy.Read(m)
		if err != nil {
			t.Fatal(err)
		}
		if zone, ok := caddy.ZoneOf(cert); !ok || zone != "box.internal" || cert.MaxPathLen != 1 ||
			cert.NotAfter.Before(time.Now().AddDate(9, 11, 0)) {
			t.Errorf("the root: zone %q %v, path length %d, until %s", zone, ok, cert.MaxPathLen, cert.NotAfter)
		}
		block, _ := pem.Decode([]byte(m.Inputs[0]))
		k, err := x509.ParsePKCS8PrivateKey(block.Bytes)
		if err != nil || !k.(*ecdsa.PrivateKey).PublicKey.Equal(cert.PublicKey) {
			t.Errorf("the sealed key is not the root's: %v", err)
		}
		if m.Modes[caddy.CertPath] != 0o644 || m.Modes[caddy.KeyPath] != 0o600 || string(m.Files[caddy.KeyPath]) != "sealed" {
			t.Errorf("modes %o %o, key %q", m.Modes[caddy.CertPath], m.Modes[caddy.KeyPath], m.Files[caddy.KeyPath])
		}
		if !slices.Contains(m.Calls, clearCA) || len(u.Calls) != 0 {
			t.Errorf("calls %q, units %q: want Caddy's old CA cleared and no restart of a stopped Caddy", m.Calls, u.Calls)
		}
	}
}

// A root of another host fails, as does one that is no root of ws's. Its devices trust it, so the
// run keeps it and names the reset.
func TestARootOfAnotherNameFails(t *testing.T) {
	t.Parallel()
	m, u := made(t, "old")
	got, err := settle(t, m, u, "new")
	if err == nil || !strings.Contains(err.Error(), "no root of new.internal") || !strings.Contains(err.Error(), "the-hosts-root") || got != nil {
		t.Errorf("run = %q, %v; want a refusal that names the reset", got, err)
	}
}

// A root of the zone whose constraint a client may skip fails, as does one that leaves an IP
// address free. Each key signs beyond the zone.
func TestARootBeyondTheZoneFails(t *testing.T) {
	t.Parallel()
	for name, loosen := range map[string]func(*x509.Certificate){
		"a constraint that is not critical": func(c *x509.Certificate) { c.PermittedDNSDomainsCritical = false },
		"no IP address excluded":            func(c *x509.Certificate) { c.ExcludedIPRanges = nil },
	} {
		m, u := made(t, "box")
		key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		template := &x509.Certificate{
			SerialNumber: big.NewInt(1), NotBefore: time.Now(), NotAfter: time.Now().AddDate(1, 0, 0),
			KeyUsage: x509.KeyUsageCertSign, BasicConstraintsValid: true, IsCA: true,
			PermittedDNSDomainsCritical: true, PermittedDNSDomains: []string{"box.internal"},
			ExcludedIPRanges: []*net.IPNet{{IP: net.IPv4zero.To4(), Mask: net.CIDRMask(0, 32)}, {IP: net.IPv6zero, Mask: net.CIDRMask(0, 128)}},
		}
		loosen(template)
		der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
		if err != nil {
			t.Fatal(err)
		}
		m.Files[caddy.CertPath] = pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
		got, err := settle(t, m, u, "box")
		if err == nil || !strings.Contains(err.Error(), "no root of box.internal") || !strings.Contains(err.Error(), "the-hosts-root") || got != nil {
			t.Errorf("%s: run = %q, %v; want a refusal that names the reset", name, got, err)
		}
	}
}

func TestASecondRunChangesNothing(t *testing.T) {
	t.Parallel()
	m, u := made(t, "box")
	if got, err := settle(t, m, u, "box"); err != nil || got != nil {
		t.Errorf("second run = %q, %v; want nothing", got, err)
	}
	m.Modes[caddy.KeyPath] = 0o644
	opensTo(m, m.Inputs[0])
	got, err := settle(t, m, u, "box")
	if err != nil || !slices.Equal(got, []string{"set owner 0:0 and mode 600 of " + caddy.KeyPath}) {
		t.Errorf("run = %q, %v; want the key's mode set", got, err)
	}
}

// A key that does not open, as after a TPM's clear, or that is another root's, fails.
func TestAKeyThatDoesNotOpenOrMatchFails(t *testing.T) {
	t.Parallel()
	m, u := made(t, "box")
	m.Results[openKey] = effecttest.Result{Err: errors.New("exit status 1")}
	if _, err := settle(t, m, u, "box"); err == nil || !strings.Contains(err.Error(), "does not open, and stays") {
		t.Errorf("run = %v, want the key's refusal", err)
	}
	other, _ := made(t, "box")
	opensTo(m, other.Inputs[0])
	if _, err := settle(t, m, u, "box"); err == nil || !strings.Contains(err.Error(), "is not the key of") {
		t.Errorf("run = %v, want the mismatch's refusal", err)
	}
}

// A lone key, as a run cut short leaves, is replaced, and Caddy restarts where it runs.
func TestALoneKeyIsReplaced(t *testing.T) {
	t.Parallel()
	m, u := made(t, "box")
	u.States[caddy.Service] = effect.UnitState{Active: true}
	delete(m.Files, caddy.CertPath)
	got, err := settle(t, m, u, "box")
	if err != nil || !slices.Equal(got, []string{want("box", "host", caddy.KeyPath)}) || !slices.Equal(u.Calls, []string{"restart caddy.service"}) {
		t.Errorf("run = %q, %v, units %q", got, err, u.Calls)
	}
}

// A lone certificate fails, as its key went outside a run and the devices trust it.
func TestALoneCertificateFails(t *testing.T) {
	t.Parallel()
	m, u := made(t, "box")
	u.States[caddy.Service] = effect.UnitState{Active: true}
	delete(m.Files, caddy.KeyPath)
	got, err := settle(t, m, u, "box")
	if err == nil || !strings.Contains(err.Error(), "the-hosts-root") || got != nil || len(u.Calls) != 0 {
		t.Errorf("run = %q, %v, units %q; want a refusal that names the reset", got, err, u.Calls)
	}
}

func TestAHostsNameThatIsNoLabelFails(t *testing.T) {
	t.Parallel()
	m, u := rootMachine("host")
	if _, err := settle(t, m, u, "Box_1"); err == nil || !strings.Contains(err.Error(), "no DNS label") {
		t.Errorf("run = %v, want a refusal", err)
	}
}
