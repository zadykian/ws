// Package caddy is the host's Caddy: its binary, built with the modules that the package's lacks,
// and the host's root. That is the CA that Caddy signs the host's sites under, made once for
// HOST.internal alone, its key sealed by systemd-creds.
package caddy

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"fmt"
	"io/fs"
	"math/big"
	"net"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/engine/core/resource"
)

const (
	// CertPath is the root's certificate, which anyone may read, as ws ubuntu host ca prints it.
	CertPath = "/etc/caddy/ws-root.crt"
	// KeyName is the sealed key's name, which caddy.service's LoadCredentialEncrypted= gives.
	KeyName = "caddy-root-key"
	// KeyPath is the sealed key.
	KeyPath = kind.SealedDir + "/" + KeyName
	// Service is Caddy's unit, which restarts on a new root.
	Service = "caddy.service"
	// Reset is the runbook's step after a root that a run refuses and never replaces.
	Reset = "remove " + CertPath + " and " + KeyPath + ", run ws ubuntu host setup, and trust the new root " +
		"on each device, as ubuntu/runbook.md#the-hosts-root says"
	// store is Caddy's data, where it keeps the intermediate of its CA ws, which the old root signed,
	// and the certificates that the intermediate signed.
	store    = "/var/lib/caddy/.local/share/caddy"
	certMode = fs.FileMode(0o644)
	keyMode  = fs.FileMode(0o600)
	years    = 10
)

// Zone is the name that the host's root signs for, and every name under it: HOST.internal.
func Zone(host string) string { return host + ".internal" }

// Root is the host's root for the zone of host, made once. host must be one DNS label of lower
// case, as /etc/hostname gives it.
func Root(m effect.Machine, u effect.Units, host string) ([]resource.Resource, error) {
	if !kind.IsDNSLabel(host) {
		return nil, fmt.Errorf("the host's name %q is no DNS label of lower case: rename the host with hostnamectl", host)
	}
	return []resource.Resource{root{m: m, u: u, zone: Zone(host)}}, nil
}

// root is the certificate and its sealed key, made together. A lone key, which a run cut short
// leaves as it writes the key first, is replaced. A lone certificate, a root of another zone, or one
// whose key does not open or match fails: a new root would need each device's trust anew.
type root struct {
	m    effect.Machine
	u    effect.Units
	zone string
}

func (r root) Plan(ctx context.Context) ([]resource.Change, error) {
	certAttrs, certErr := r.m.RootAttrs(CertPath)
	keyAttrs, keyErr := r.m.RootAttrs(KeyPath)
	for _, err := range []error{certErr, keyErr} {
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
	}
	switch {
	case certErr != nil && keyErr != nil:
		return []resource.Change{makeRoot{r: r, key: kind.SealKey(r.m)}}, nil
	case certErr != nil:
		return []resource.Change{makeRoot{r: r, key: kind.SealKey(r.m), lone: KeyPath}}, nil
	case keyErr != nil:
		return nil, fmt.Errorf("%s stands with no key %s, which no run leaves: %s", CertPath, KeyPath, Reset)
	}
	cert, err := Read(r.m)
	if err != nil {
		return nil, fmt.Errorf("%w: %s", err, Reset)
	}
	if zone, _ := ZoneOf(cert); zone != r.zone {
		return nil, fmt.Errorf("%s is no root of %s alone, as ws makes one: %s", CertPath, r.zone, Reset)
	}
	if err := r.opens(ctx, cert); err != nil {
		return nil, err
	}
	var cs []resource.Change
	if want := (effect.Attrs{Mode: certMode}); certAttrs != want {
		cs = append(cs, setMode{m: r.m, path: CertPath, mode: certMode})
	}
	if want := (effect.Attrs{Mode: keyMode}); keyAttrs != want {
		cs = append(cs, setMode{m: r.m, path: KeyPath, mode: keyMode})
	}
	return cs, nil
}

// opens fails where the sealed key does not open, or is not the certificate's. The key passes
// through ws's memory alone.
func (r root) opens(ctx context.Context, cert *x509.Certificate) error {
	text, err := r.m.Run(ctx, "systemd-creds", "decrypt", "--name="+KeyName, "--newline=no", KeyPath, "-")
	defer clear(text)
	if err != nil {
		return fmt.Errorf("the root's key %s does not open, and stays: %w: %s", KeyPath, err, Reset)
	}
	block, _ := pem.Decode(text)
	if block == nil {
		return fmt.Errorf("the root's key %s holds no PEM block: %s", KeyPath, Reset)
	}
	defer clear(block.Bytes)
	key, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return fmt.Errorf("the root's key %s holds no PKCS #8 key: %s", KeyPath, Reset)
	}
	signer, ok := key.(*ecdsa.PrivateKey)
	if !ok || !signer.PublicKey.Equal(cert.PublicKey) {
		return fmt.Errorf("the root's key %s is not the key of %s: %s", KeyPath, CertPath, Reset)
	}
	return nil
}

// Read reads the root's certificate from CertPath.
func Read(m effect.Machine) (*x509.Certificate, error) {
	text, err := m.ReadFile(CertPath)
	if err != nil {
		return nil, err
	}
	block, _ := pem.Decode(text)
	if block == nil || block.Type != "CERTIFICATE" {
		return nil, fmt.Errorf("%s holds no PEM certificate", CertPath)
	}
	return x509.ParseCertificate(block.Bytes)
}

// ZoneOf gives the zone of a root that ws made, and whether cert is one. Such a root is a CA whose
// critical constraint permits the names of one zone HOST.internal, and no IP address.
func ZoneOf(cert *x509.Certificate) (string, bool) {
	if !cert.IsCA || !cert.PermittedDNSDomainsCritical || len(cert.PermittedDNSDomains) != 1 ||
		len(cert.PermittedIPRanges) != 0 || !slices.EqualFunc(cert.ExcludedIPRanges, everyIP(), sameNet) {
		return "", false
	}
	zone := cert.PermittedDNSDomains[0]
	host, ok := strings.CutSuffix(zone, ".internal")
	if !ok || !kind.IsDNSLabel(host) {
		return "", false
	}
	return zone, true
}

// everyIP is every address of both families. A constraint on names alone leaves an IP address
// free, so a root excludes them all, and its key signs for no address.
func everyIP() []*net.IPNet {
	return []*net.IPNet{{IP: net.IPv4zero.To4(), Mask: net.CIDRMask(0, 32)}, {IP: net.IPv6zero, Mask: net.CIDRMask(0, 128)}}
}

func sameNet(a, b *net.IPNet) bool { return a.IP.Equal(b.IP) && bytes.Equal(a.Mask, b.Mask) }

// newRoot makes a P-256 key and its self-signed root for zone alone, valid from an hour before now,
// for a device's clock that lags.
func newRoot(zone string, now time.Time) (*ecdsa.PrivateKey, []byte, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, nil, err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return nil, nil, err
	}
	template := &x509.Certificate{
		SerialNumber: serial,
		Subject:      pkix.Name{CommonName: "ws root of " + zone, Organization: []string{"ws"}},
		NotBefore:    now.Add(-time.Hour), NotAfter: now.AddDate(years, 0, 0),
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
		BasicConstraintsValid: true, IsCA: true, MaxPathLen: 1,
		PermittedDNSDomainsCritical: true, PermittedDNSDomains: []string{zone}, ExcludedIPRanges: everyIP(),
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	return key, der, err
}

// makeRoot makes the key in ws's memory, seals it, and writes the certificate beside it. Caddy's
// intermediate of the old root goes, with what it signed, so that Caddy makes them anew under the
// new one at its restart.
type makeRoot struct {
	r    root
	key  string
	lone string
}

func (c makeRoot) String() string {
	what := "make the root of " + c.r.zone + " as " + CertPath + ", its key sealed as " + KeyPath + " by the key " + c.key
	if c.lone != "" {
		what += ", in place of the lone " + c.lone
	}
	return what + ", and restart " + Service + " where it runs"
}

func (c makeRoot) Apply(ctx context.Context) error {
	m := c.r.m
	key, der, err := newRoot(c.r.zone, time.Now())
	if err != nil {
		return err
	}
	raw, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return err
	}
	plain := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: raw})
	clear(raw)
	defer clear(plain)
	for dir, mode := range map[string]fs.FileMode{kind.SealedDir: 0o700, path.Dir(CertPath): 0o755} {
		if err := makeDir(m, dir, mode); err != nil {
			return err
		}
	}
	sealed, err := m.RunInput(ctx, plain, "systemd-creds", "encrypt", "--with-key="+c.key, "--name="+KeyName, "-", "-")
	if err != nil {
		return err
	}
	if err := m.WriteAtomic(KeyPath, sealed, effect.Attrs{Mode: keyMode}); err != nil {
		return err
	}
	cert := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	if err := m.WriteAtomic(CertPath, cert, effect.Attrs{Mode: certMode}); err != nil {
		return err
	}
	if _, err := m.RunRoot(ctx, "rm", "-rf", "--", store+"/pki/authorities/ws", store+"/certificates/ws"); err != nil {
		return err
	}
	st, err := c.r.u.State(ctx, Service)
	if err != nil || !st.Active {
		return err
	}
	return c.r.u.Restart(ctx, Service)
}

// makeDir makes a missing dir, root's at mode.
func makeDir(m effect.Machine, dir string, mode fs.FileMode) error {
	if _, err := m.Stat(dir); !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return m.Mkdir(dir, mode)
}

// setMode sets a file root's with mode.
type setMode struct {
	m    effect.Machine
	path string
	mode fs.FileMode
}

func (c setMode) String() string {
	return fmt.Sprintf("set owner 0:0 and mode %o of %s", c.mode, c.path)
}

func (c setMode) Apply(context.Context) error {
	if err := c.m.Chown(c.path, 0, 0); err != nil {
		return err
	}
	return c.m.Chmod(c.path, c.mode)
}
