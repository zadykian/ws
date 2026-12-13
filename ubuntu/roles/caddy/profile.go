package caddy

import (
	"bytes"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"fmt"
	"strings"
	"text/template"
)

// identifier names the profile, after the repository. A host's profile keeps its name across
// roots, so that the install of a new one replaces the old.
const identifier = "com.github.zadykian.ws.root."

// profile is the .mobileconfig of one root: a plist whose one payload the Mac and the iPad take
// as a root. Each of its values is a label, a UUID or base64, so none needs XML's escapes.
var profile = template.Must(template.New("profile").Parse(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>PayloadContent</key>
	<array>
		<dict>
			<key>PayloadCertificateFileName</key>
			<string>ws-root-{{ .Host }}.crt</string>
			<key>PayloadContent</key>
			<data>
{{ range .Lines }}			{{ . }}
{{ end }}			</data>
			<key>PayloadDisplayName</key>
			<string>ws root of {{ .Zone }}</string>
			<key>PayloadIdentifier</key>
			<string>{{ .ID }}.cert</string>
			<key>PayloadType</key>
			<string>com.apple.security.root</string>
			<key>PayloadUUID</key>
			<string>{{ .Inner }}</string>
			<key>PayloadVersion</key>
			<integer>1</integer>
		</dict>
	</array>
	<key>PayloadDescription</key>
	<string>Trusts the sites of {{ .Zone }}, and no other name.</string>
	<key>PayloadDisplayName</key>
	<string>ws root of {{ .Zone }}</string>
	<key>PayloadIdentifier</key>
	<string>{{ .ID }}</string>
	<key>PayloadRemovalDisallowed</key>
	<false/>
	<key>PayloadType</key>
	<string>Configuration</string>
	<key>PayloadUUID</key>
	<string>{{ .Outer }}</string>
	<key>PayloadVersion</key>
	<integer>1</integer>
</dict>
</plist>
`))

// Profile gives the .mobileconfig that installs cert, a root of ws's, on the Mac or the iPad. Its
// UUIDs come from the certificate's SHA-256, so the same root gives the same bytes.
func Profile(cert *x509.Certificate) ([]byte, error) {
	zone, ok := ZoneOf(cert)
	if !ok {
		return nil, fmt.Errorf("%s holds no root of ws's: %s", CertPath, Reset)
	}
	host := strings.TrimSuffix(zone, ".internal")
	sum := sha256.Sum256(cert.Raw)
	text := base64.StdEncoding.EncodeToString(cert.Raw)
	var lines []string
	for len(text) > 64 {
		lines, text = append(lines, text[:64]), text[64:]
	}
	var out bytes.Buffer
	err := profile.Execute(&out, struct {
		Host, Zone, ID, Outer, Inner string
		Lines                        []string
	}{host, zone, identifier + host, uuid(sum[:16]), uuid(sum[16:]), append(lines, text)})
	return out.Bytes(), err
}

// uuid formats 16 bytes as a UUID of version 4, whose form the profile's payloads take.
func uuid(b []byte) string {
	u := [16]byte(b)
	u[6] = u[6]&0x0f | 0x40
	u[8] = u[8]&0x3f | 0x80
	return fmt.Sprintf("%X-%X-%X-%X-%X", u[0:4], u[4:6], u[6:8], u[8:10], u[10:16])
}
