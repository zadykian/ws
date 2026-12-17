package vpn

import (
	"bytes"
	"encoding/base64"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"software.sslmate.com/src/go-pkcs12"

	"github.com/zadykian/ws/internal/ikewardinstall"
	"github.com/zadykian/ws/macos/roles/vpn/vpntest"
)

var corp = Network{DNS: "10.20.0.53", Domains: []string{"corp.test", "corp.example"}}

func build(t *testing.T, n Network, sswan string) (map[string]any, string, vpntest.Inputs) {
	t.Helper()
	in := vpntest.New(t)
	data, password, err := Build(n, Secrets{P12: in.P12, Password: []byte(vpntest.Password), Sswan: []byte(sswan)})
	if err != nil {
		t.Fatal(err)
	}
	top, _ := decode(t, data).(map[string]any)
	return top, password, in
}

func TestTheProfileIsASystemOneThatAReinstallReplaces(t *testing.T) {
	t.Parallel()
	top, _, _ := build(t, corp, vpntest.Sswan)
	for key, want := range map[string]any{"PayloadType": "Configuration", "PayloadIdentifier": "ws.vpn",
		"PayloadScope": "System", "PayloadRemovalDisallowed": false, "PayloadVersion": 1} {
		if top[key] != want {
			t.Errorf("%s = %v, want %v", key, top[key], want)
		}
	}
	if got := payloads(t, top); len(got) != 3 || got["com.apple.vpn.managed"] == nil ||
		got["com.apple.security.pkcs12"] == nil || got["com.apple.security.root"] == nil {
		t.Errorf("the payloads are %v, want the VPN's, the .p12's and the CA's", got)
	}
}

func TestTheVPNTakesTheSswansAddressAndTheSecretsDNS(t *testing.T) {
	t.Parallel()
	top, _, _ := build(t, corp, vpntest.Sswan)
	by := payloads(t, top)
	vpn := by["com.apple.vpn.managed"]
	if vpn["VPNType"] != "IKEv2" || vpn["UserDefinedName"] != "ws VPN" {
		t.Errorf("VPNType %v and UserDefinedName %v, want IKEv2 and ws VPN", vpn["VPNType"], vpn["UserDefinedName"])
	}
	ikev2, _ := vpn["IKEv2"].(map[string]any)
	for key, want := range map[string]any{"RemoteAddress": "198.51.100.7", "RemoteIdentifier": "198.51.100.7",
		"LocalIdentifier": "fixture client", "AuthenticationMethod": "Certificate", "CertificateType": "ECDSA256",
		"ServerCertificateIssuerCommonName": "fixture CA", "EnforceRoutes": true, "OnDemandEnabled": 0,
		"IncludeAllNetworks": false, "EnablePFS": 0, "DeadPeerDetectionRate": "Medium",
		"PayloadCertificateUUID": by["com.apple.security.pkcs12"]["PayloadUUID"]} {
		if ikev2[key] != want {
			t.Errorf("IKEv2's %s = %v, want %v", key, ikev2[key], want)
		}
	}
	ike, _ := ikev2["IKESecurityAssociationParameters"].(map[string]any)
	child, _ := ikev2["ChildSecurityAssociationParameters"].(map[string]any)
	for _, sa := range []map[string]any{ike, child} {
		if sa["EncryptionAlgorithm"] != "AES-256-GCM" || sa["DiffieHellmanGroup"] != 19 || sa["LifeTimeInMinutes"] != 1410 {
			t.Errorf("a security association is %v, want AES-256-GCM, group 19 and 1410 minutes", sa)
		}
	}
	dns, _ := vpn["DNS"].(map[string]any)
	if got := dns["ServerAddresses"]; len(got.([]any)) != 1 || got.([]any)[0] != "10.20.0.53" {
		t.Errorf("ServerAddresses = %v, want WS_VPN_DNS alone", got)
	}
	if got := dns["SupplementalMatchDomains"].([]any); len(got) != 2 || got[0] != "corp.test" || got[1] != "corp.example" {
		t.Errorf("SupplementalMatchDomains = %v, want WS_VPN_DOMAINS", got)
	}
	if dns["DNSProtocol"] != "Cleartext" || dns["SupplementalMatchDomainsNoSearch"] != 1 {
		t.Errorf("the DNS is %v, want Cleartext with no search", dns)
	}
}

func TestTheSswansIdentitiesWinOverTheDefaults(t *testing.T) {
	t.Parallel()
	sswan := `{"remote": {"addr": "vpn.example", "id": "@server"}, "local": {"id": "@client"}}`
	top, _, _ := build(t, corp, sswan)
	ikev2, _ := payloads(t, top)["com.apple.vpn.managed"]["IKEv2"].(map[string]any)
	if ikev2["RemoteAddress"] != "vpn.example" || ikev2["RemoteIdentifier"] != "@server" || ikev2["LocalIdentifier"] != "@client" {
		t.Errorf("IKEv2 is %v, want the .sswan's address and ids", ikev2)
	}
}

// The .p12 inside opens by the one-time password alone, and the profile holds no password.
func TestTheKeyGoesInANewP12UnderTheOneTimePassword(t *testing.T) {
	t.Parallel()
	top, password, in := build(t, corp, vpntest.Sswan)
	by := payloads(t, top)
	p12, _ := by["com.apple.security.pkcs12"]["PayloadContent"].([]byte)
	if len(password) < 20 {
		t.Errorf("the one-time password is %d characters, want 20 at least", len(password))
	}
	if _, _, _, err := pkcs12.DecodeChain(p12, vpntest.Password); err == nil {
		t.Error("the profile's .p12 opens by the real password")
	}
	_, leaf, _, err := pkcs12.DecodeChain(p12, password)
	if err != nil || leaf.Subject.CommonName != "fixture client" {
		t.Fatalf("the profile's .p12 by the one-time password: %v, %v", leaf, err)
	}
	if by["com.apple.security.pkcs12"]["KeyIsExtractable"] != false {
		t.Error("the key is extractable")
	}
	if ca, _ := by["com.apple.security.root"]["PayloadContent"].([]byte); !bytes.Equal(ca, in.CA.Raw) {
		t.Error("the root payload is not the CA")
	}
	_, other, err := Build(corp, Secrets{P12: in.P12, Password: []byte(vpntest.Password), Sswan: []byte(vpntest.Sswan)})
	if err != nil || other == password {
		t.Errorf("a second build gave the password again, or failed: %v", err)
	}
	data, _, _ := Build(corp, Secrets{P12: in.P12, Password: []byte(vpntest.Password), Sswan: []byte(vpntest.Sswan)})
	if bytes.Contains(data, []byte(vpntest.Password)) {
		t.Error("the profile holds the real password")
	}
}

// Each refusal names the input, never its value.
func TestBuildRefusesAndKeepsTheValuesOut(t *testing.T) {
	t.Parallel()
	in := vpntest.New(t)
	other := vpntest.New(t)
	for name, tt := range map[string]struct {
		n     Network
		s     Secrets
		names string
	}{
		"a loopback resolver":  {Network{DNS: "127.0.0.53", Domains: corp.Domains}, Secrets{}, ikewardinstall.DNSVar},
		"no resolver":          {Network{Domains: corp.Domains}, Secrets{}, ikewardinstall.DNSVar},
		"no domain":            {Network{DNS: corp.DNS}, Secrets{}, ikewardinstall.DomainsVar},
		"a domain twice":       {Network{DNS: corp.DNS, Domains: []string{"corp.test", "corp.test"}}, Secrets{}, ikewardinstall.DomainsVar},
		"a domain in capitals": {Network{DNS: corp.DNS, Domains: []string{"Corp.test"}}, Secrets{}, ikewardinstall.DomainsVar},
		"a .sswan of no JSON":  {corp, Secrets{P12: in.P12, Password: []byte(vpntest.Password), Sswan: []byte("secret-sswan")}, ikewardinstall.SswanVar},
		"no address":           {corp, Secrets{P12: in.P12, Password: []byte(vpntest.Password), Sswan: []byte(`{"remote": {}}`)}, "remote.addr"},
		"a wrong password":     {corp, Secrets{P12: in.P12, Password: []byte("secret-wrong"), Sswan: []byte(vpntest.Sswan)}, ikewardinstall.PasswordVar},
		"a .p12 of no .p12":    {corp, Secrets{P12: []byte("secret-p12"), Password: []byte(vpntest.Password), Sswan: []byte(vpntest.Sswan)}, ikewardinstall.P12Var},
		"another CA's remote":  {corp, Secrets{P12: stripped(t, in), Password: []byte(vpntest.Password), Sswan: []byte(remoteCert(other))}, "the CA that signed"},
		"a remote.cert of no base64": {corp, Secrets{P12: in.P12, Password: []byte(vpntest.Password),
			Sswan: []byte(`{"remote": {"addr": "198.51.100.7", "cert": "secret!"}}`)}, "not base64"},
	} {
		_, _, err := Build(tt.n, tt.s)
		if err == nil || !strings.Contains(err.Error(), tt.names) || strings.Contains(err.Error(), "secret") {
			t.Errorf("%s: %v, want an error that names %q and no value", name, err, tt.names)
		}
	}
}

// The CA comes from the .sswan where the .p12 lacks it.
func TestTheCAComesFromTheSswanToo(t *testing.T) {
	t.Parallel()
	in := vpntest.New(t)
	data, _, err := Build(corp, Secrets{P12: stripped(t, in), Password: []byte(vpntest.Password), Sswan: []byte(remoteCert(in))})
	if err != nil {
		t.Fatal(err)
	}
	top, _ := decode(t, data).(map[string]any)
	if ca, _ := payloads(t, top)["com.apple.security.root"]["PayloadContent"].([]byte); !bytes.Equal(ca, in.CA.Raw) {
		t.Error("the root payload is not the .sswan's CA")
	}
}

// stripped is in's .p12 without the CA.
func stripped(t *testing.T, in vpntest.Inputs) []byte {
	t.Helper()
	key, leaf, _, err := pkcs12.DecodeChain(in.P12, vpntest.Password)
	if err != nil {
		t.Fatal(err)
	}
	p12, err := pkcs12.Modern.Encode(key, leaf, nil, vpntest.Password)
	if err != nil {
		t.Fatal(err)
	}
	return p12
}

func remoteCert(in vpntest.Inputs) string {
	return `{"remote": {"addr": "198.51.100.7", "cert": "` + base64.StdEncoding.EncodeToString(in.CA.Raw) + `"}}`
}

// plutil runs on macOS alone: CI's client job runs this test there.
func TestTheProfilePassesPlutil(t *testing.T) {
	t.Parallel()
	if _, err := exec.LookPath("plutil"); err != nil {
		t.Skip("plutil is macOS's")
	}
	in := vpntest.New(t)
	data, _, err := Build(corp, Secrets{P12: in.P12, Password: []byte(vpntest.Password), Sswan: []byte(vpntest.Sswan)})
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "corp.mobileconfig")
	if err := os.WriteFile(file, data, 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), "plutil", "-lint", file) //nolint:gosec // G204: the test's own file
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, io.Discard
	if err := cmd.Run(); err != nil {
		t.Errorf("plutil -lint: %v: %s", err, out.String())
	}
}
