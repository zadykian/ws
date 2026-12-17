package values

import (
	"strings"
	"testing"
)

func TestDomainCheckTakesAPublicDomain(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		ok   bool
	}{
		{"example.com", true},
		{"dev.example.com", true},
		{"a-1.example", true},
		{"example", false},
		{"Example.com", false},
		{"example.com.", false},
		{".example.com", false},
		{"-a.example", false},
		{"a_b.example", false},
		{"example.com/x", false},
		{"a b.example", false},
		{"{env.X}.example", false},
		{"", false},
	} {
		d := defaultDomain()
		d.Name = tc.name
		err := d.check()
		if (err == nil) != tc.ok {
			t.Errorf("%q: check = %v, want ok %v", tc.name, err, tc.ok)
		}
		if err != nil && !strings.Contains(err.Error(), "WS_DOMAIN") {
			t.Errorf("%q: %v names no key", tc.name, err)
		}
	}
}

// The Caddyfile holds the directory bare, so a blank, a quote or a brace never reaches it.
func TestDomainCheckTakesAPlainHTTPSDirectory(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		directory string
		ok        bool
	}{
		{"https://acme-staging-v02.api.letsencrypt.org/directory", true},
		{"https://ca.example:8443/acme/directory", true},
		{"http://ca.example/directory", false},
		{"https:///directory", false},
		{"https://u@ca.example/directory", false},
		{"https://ca.example/directory?x", false},
		{"https://ca.example/directory?", false},
		{"https://ca.example/directory#x", false},
		{"https://ca.example/a b", false},
		{"https://ca.example/{env.X}", false},
		{`https://ca.example/"x"`, false},
		{"https://ca.example/x\n", false},
		{"", false},
	} {
		d := defaultDomain()
		d.ACMEDirectory = tc.directory
		err := d.check()
		if (err == nil) != tc.ok {
			t.Errorf("%q: check = %v, want ok %v", tc.directory, err, tc.ok)
		}
		if err != nil && !strings.Contains(err.Error(), "WS_ACME_DIRECTORY") {
			t.Errorf("%q: %v names no key", tc.directory, err)
		}
	}
}

func TestParseHostTakesTheDomain(t *testing.T) {
	t.Parallel()
	if err := DefaultHost().Domain.check(); err != nil {
		t.Errorf("the default: %v", err)
	}
	h, err := ParseHost([]byte("WS_DOMAIN: example.com\n"))
	if err != nil || h.Domain.Name != "example.com" {
		t.Errorf("ParseHost = %+v, %v, want example.com", h.Domain, err)
	}
	h, err = ParseHost([]byte("WS_ACME_DIRECTORY: https://ca.example/directory\n"))
	if err != nil || h.Domain.ACMEDirectory != "https://ca.example/directory" {
		t.Errorf("ParseHost = %+v, %v, want the directory of ca.example", h.Domain, err)
	}
	if _, err := ParseHost([]byte("WS_DOMAIN: example\n")); err == nil || !strings.Contains(err.Error(), "WS_DOMAIN") {
		t.Errorf("ParseHost of one label = %v, want WS_DOMAIN refused", err)
	}
}
