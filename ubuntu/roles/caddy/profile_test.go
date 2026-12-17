package caddy_test

import (
	"bytes"
	"crypto/x509"
	"encoding/base64"
	"encoding/xml"
	"errors"
	"io"
	"regexp"
	"strings"
	"testing"

	"github.com/zadykian/ws/ubuntu/roles/caddy"
)

// plist reads a property list's dict, array, string, data and integer elements, as the Mac does.
func plist(t *testing.T, d *xml.Decoder, start xml.StartElement) any {
	t.Helper()
	switch start.Name.Local {
	case "dict":
		dict, key := map[string]any{}, ""
		for each(t, d, func(e xml.StartElement) {
			if e.Name.Local == "key" {
				key = text(t, d, e)
			} else {
				dict[key] = plist(t, d, e)
			}
		}) {
		}
		return dict
	case "array":
		var list []any
		for each(t, d, func(e xml.StartElement) { list = append(list, plist(t, d, e)) }) {
		}
		return list
	case "true", "false":
		if err := d.Skip(); err != nil {
			t.Fatal(err)
		}
		return start.Name.Local == "true"
	}
	return text(t, d, start)
}

// each calls f on the next child element, and reports false at the parent's end.
func each(t *testing.T, d *xml.Decoder, f func(xml.StartElement)) bool {
	t.Helper()
	for {
		tok, err := d.Token()
		if err != nil {
			t.Fatal(err)
		}
		switch e := tok.(type) {
		case xml.StartElement:
			f(e)
			return true
		case xml.EndElement:
			return false
		}
	}
}

func text(t *testing.T, d *xml.Decoder, e xml.StartElement) string {
	t.Helper()
	var s string
	if err := d.DecodeElement(&s, &e); err != nil {
		t.Fatal(err)
	}
	return s
}

// parse reads the profile's top dict.
func parse(t *testing.T, data []byte) map[string]any {
	t.Helper()
	d := xml.NewDecoder(bytes.NewReader(data))
	for {
		tok, err := d.Token()
		if errors.Is(err, io.EOF) {
			t.Fatal("no plist")
		}
		if err != nil {
			t.Fatal(err)
		}
		if e, ok := tok.(xml.StartElement); ok && e.Name.Local == "dict" {
			return plist(t, d, e).(map[string]any)
		}
	}
}

// The profile installs the root alone, by an identifier of the host's, which the install of a new
// root replaces. The same root gives the same bytes.
func TestTheProfileHoldsTheRootAsItsOnePayload(t *testing.T) {
	t.Parallel()
	m, _ := made(t, "box")
	cert, err := caddy.Read(m)
	if err != nil {
		t.Fatal(err)
	}
	data, err := caddy.Profile(cert)
	if err != nil {
		t.Fatal(err)
	}
	if again, _ := caddy.Profile(cert); !bytes.Equal(data, again) {
		t.Error("two profiles of one root differ")
	}
	top := parse(t, data)
	payloads, _ := top["PayloadContent"].([]any)
	if top["PayloadType"] != "Configuration" || top["PayloadIdentifier"] != "com.github.zadykian.ws.root.box" || len(payloads) != 1 {
		t.Fatalf("the profile: %v", top)
	}
	root := payloads[0].(map[string]any)
	der, err := base64.StdEncoding.DecodeString(strings.Join(strings.Fields(root["PayloadContent"].(string)), ""))
	if err != nil || !bytes.Equal(der, cert.Raw) || root["PayloadType"] != "com.apple.security.root" {
		t.Errorf("the payload: %v, %v", root, err)
	}
	id := regexp.MustCompile(`^[0-9A-F]{8}-[0-9A-F]{4}-4[0-9A-F]{3}-[89AB][0-9A-F]{3}-[0-9A-F]{12}$`)
	if !id.MatchString(top["PayloadUUID"].(string)) || !id.MatchString(root["PayloadUUID"].(string)) || top["PayloadUUID"] == root["PayloadUUID"] {
		t.Errorf("UUIDs %v and %v", top["PayloadUUID"], root["PayloadUUID"])
	}
	other, _ := made(t, "box")
	otherCert, _ := caddy.Read(other)
	if next, _ := caddy.Profile(otherCert); parse(t, next)["PayloadUUID"] == top["PayloadUUID"] {
		t.Error("a new root of the host keeps the old one's UUID")
	}
}

func TestTheProfileRefusesACertificateThatIsNoRootOfWss(t *testing.T) {
	t.Parallel()
	m, _ := made(t, "box")
	cert, _ := caddy.Read(m)
	leaf := *cert
	leaf.IsCA = false
	if _, err := caddy.Profile(&leaf); err == nil {
		t.Error("a certificate that is no CA gave a profile")
	}
	if _, err := caddy.Profile(&x509.Certificate{}); err == nil {
		t.Error("an empty certificate gave a profile")
	}
}
