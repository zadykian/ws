// Package vpn installs the VPN's profile for macOS's own IKEv2 client, from a server's secrets,
// and takes it off. The maintainer approves the install in System Settings, as macOS takes no
// profile from a command.
package vpn

import (
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"

	"software.sslmate.com/src/go-pkcs12"

	"github.com/zadykian/ws/internal/ikewardinstall"
	"github.com/zadykian/ws/macos/values"
)

// Secrets are the profile's inputs in a server's secrets: the .p12 decoded, its password, and the
// .sswan, whose address and identities the profile takes.
type Secrets struct {
	P12, Password, Sswan []byte
}

// Network is what the server's values give the profile: the Mac's name of the server, the VPN's
// resolver, and the domains whose names go to it.
type Network struct {
	Name, DNS string
	Domains   []string
}

// Identifier names the profile of the server called name: a second install replaces the profile
// by it, and uninstall removes it by it.
func Identifier(name string) string { return "ws.vpn." + name }

// Service is the VPN's name in the menu bar and in scutil's list.
func Service(name string) string { return "ws " + name }

// sswan holds the .sswan's fields that the profile takes. ikev2setup.sh writes the address alone,
// and leaves the identities to their defaults.
type sswan struct {
	Remote struct {
		Addr string `json:"addr"`
		ID   string `json:"id"`
		Cert string `json:"cert"`
	} `json:"remote"`
	Local struct {
		ID string `json:"id"`
	} `json:"local"`
}

// Build returns the profile of n from s, and the one-time password of the .p12 inside. The key
// goes in a new .p12 under that password, and the profile holds no password: macOS keeps a stored
// profile obfuscated, not encrypted. An error names an input alone, never its value.
func Build(n Network, s Secrets) (profile []byte, password string, err error) {
	if !values.IsName(n.Name) {
		return nil, "", fmt.Errorf("%q is no server's name: %s", n.Name, values.NameForm)
	}
	var sw sswan
	// json's error may quote the input, so it stays out.
	if json.Unmarshal(s.Sswan, &sw) != nil {
		return nil, "", fmt.Errorf("%s is not a .sswan's JSON: set it again from the server's profile",
			ikewardinstall.SswanVar)
	}
	if sw.Remote.Addr == "" {
		return nil, "", fmt.Errorf("%s holds no remote.addr, the VPN's address", ikewardinstall.SswanVar)
	}
	key, leaf, chain, err := pkcs12.DecodeChain(s.P12, string(s.Password))
	if err != nil {
		return nil, "", fmt.Errorf("cannot open %s by %s: %w", ikewardinstall.P12Var, ikewardinstall.PasswordVar, err)
	}
	kind, err := certificateType(key)
	if err != nil {
		return nil, "", err
	}
	ca, err := issuer(leaf, chain, sw.Remote.Cert)
	if err != nil {
		return nil, "", err
	}
	password = rand.Text()
	// Apple's import of a .p12 takes 3DES where it may refuse AES. The one-time password holds 130
	// random bits, so the weak cipher guards it enough.
	wrapped, err := pkcs12.LegacyDES.Encode(key, leaf, chain, password)
	if err != nil {
		return nil, "", fmt.Errorf("cannot wrap the key of %s again: %w", ikewardinstall.P12Var, err)
	}
	local := sw.Local.ID
	if local == "" {
		local = leaf.Subject.CommonName
	}
	remote := sw.Remote.ID
	if remote == "" {
		remote = sw.Remote.Addr
	}
	return plist(top(n, wrapped, ca, kind, local, remote, sw.Remote.Addr)), password, nil
}

// certificateType is the profile's name of the key's kind.
func certificateType(key any) (string, error) {
	switch k := key.(type) {
	case *rsa.PrivateKey:
		return "RSA", nil
	case *ecdsa.PrivateKey:
		switch k.Curve {
		case elliptic.P256():
			return "ECDSA256", nil
		case elliptic.P384():
			return "ECDSA384", nil
		case elliptic.P521():
			return "ECDSA521", nil
		}
	case ed25519.PrivateKey:
		return "Ed25519", nil
	}
	return "", fmt.Errorf("the key of %s is of a kind that macOS's IKEv2 takes not", ikewardinstall.P12Var)
}

// issuer is the CA that signed leaf, from the .p12's chain or the .sswan's remote.cert, in base64.
// The server's certificate comes from the same CA, as ikev2setup.sh makes both.
func issuer(leaf *x509.Certificate, chain []*x509.Certificate, remoteCert string) (*x509.Certificate, error) {
	candidates := chain
	if remoteCert != "" {
		der, err := base64.StdEncoding.DecodeString(remoteCert)
		if err != nil {
			return nil, fmt.Errorf("the remote.cert of %s is not base64", ikewardinstall.SswanVar)
		}
		cert, err := x509.ParseCertificate(der)
		if err != nil {
			return nil, fmt.Errorf("the remote.cert of %s is no certificate: %w", ikewardinstall.SswanVar, err)
		}
		candidates = append(candidates, cert)
	}
	for _, ca := range candidates {
		if ca.IsCA && leaf.CheckSignatureFrom(ca) == nil {
			return ca, nil
		}
	}
	return nil, errors.New("neither the .p12 nor the .sswan holds the CA that signed the client's certificate")
}

// top is the profile: the VPN's payload, the .p12's and the CA's, System's, and removable.
func top(n Network, p12 []byte, ca *x509.Certificate, kind, local, remote, addr string) dict {
	id := Identifier(n.Name)
	p12UUID := uuid()
	// hwdsl2's proposals, which the server takes, and which ended macOS 14's reconnects.
	ike := dict{{"EncryptionAlgorithm", "AES-256-GCM"}, {"IntegrityAlgorithm", "SHA2-256"},
		{"DiffieHellmanGroup", 19}, {"LifeTimeInMinutes", 1410}}
	child := dict{{"EncryptionAlgorithm", "AES-256-GCM"}, {"DiffieHellmanGroup", 19}, {"LifeTimeInMinutes", 1410}}
	ikev2 := dict{
		{"RemoteAddress", addr}, {"RemoteIdentifier", remote}, {"LocalIdentifier", local},
		{"AuthenticationMethod", "Certificate"}, {"CertificateType", kind}, {"PayloadCertificateUUID", p12UUID},
		{"ServerCertificateIssuerCommonName", ca.Subject.CommonName}, {"ExtendedAuthEnabled", 0},
		{"IKESecurityAssociationParameters", ike}, {"ChildSecurityAssociationParameters", child},
		{"EnablePFS", 0}, {"DeadPeerDetectionRate", "Medium"}, {"DisableMOBIKE", 0}, {"DisableRedirect", 1},
		{"UseConfigurationAttributeInternalIPSubnet", 0}, {"IncludeAllNetworks", false},
		// The VPN's routes win over a LAN's that overlap them, as no floor guards them on the Mac.
		{"EnforceRoutes", true},
		// On and off by hand: the one shared certificate would take the server's traffic.
		{"OnDemandEnabled", 0},
	}
	dns := dict{{"ServerAddresses", []string{n.DNS}}, {"SupplementalMatchDomains", n.Domains},
		{"SupplementalMatchDomainsNoSearch", 1}, {"DNSProtocol", "Cleartext"}}
	payloads := []dict{
		{{"PayloadType", "com.apple.vpn.managed"}, {"PayloadIdentifier", id + ".vpn"}, {"PayloadUUID", uuid()},
			{"PayloadVersion", 1}, {"PayloadDisplayName", Service(n.Name)}, {"UserDefinedName", Service(n.Name)},
			{"VPNType", "IKEv2"}, {"IKEv2", ikev2}, {"DNS", dns}},
		{{"PayloadType", "com.apple.security.pkcs12"}, {"PayloadIdentifier", id + ".p12"}, {"PayloadUUID", p12UUID},
			{"PayloadVersion", 1}, {"PayloadDisplayName", "the VPN's key of " + n.Name},
			{"PayloadCertificateFileName", n.Name + ".p12"}, {"PayloadContent", p12}, {"KeyIsExtractable", false}},
		{{"PayloadType", "com.apple.security.root"}, {"PayloadIdentifier", id + ".ca"}, {"PayloadUUID", uuid()},
			{"PayloadVersion", 1}, {"PayloadDisplayName", "the VPN's CA of " + n.Name},
			{"PayloadCertificateFileName", n.Name + "-ca.cer"}, {"PayloadContent", ca.Raw}},
	}
	return dict{
		{"PayloadType", "Configuration"}, {"PayloadIdentifier", id}, {"PayloadUUID", uuid()}, {"PayloadVersion", 1},
		{"PayloadDisplayName", "ws VPN of " + n.Name}, {"PayloadScope", "System"},
		{"PayloadRemovalDisallowed", false}, {"PayloadContent", payloads},
	}
}

// uuid is a new random UUID, of the form the payloads take.
func uuid() string {
	var u [16]byte
	_, _ = rand.Read(u[:])
	u[6] = u[6]&0x0f | 0x40
	u[8] = u[8]&0x3f | 0x80
	return fmt.Sprintf("%X-%X-%X-%X-%X", u[0:4], u[4:6], u[6:8], u[8:10], u[10:16])
}
