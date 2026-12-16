package values

import (
	"strings"
	"testing"
)

func TestDomainCheckTakesAPublicDomain(t *testing.T) {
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
		err := Domain{Name: tc.name}.check()
		if (err == nil) != tc.ok {
			t.Errorf("%q: check = %v, want ok %v", tc.name, err, tc.ok)
		}
		if err != nil && !strings.Contains(err.Error(), "WS_DOMAIN") {
			t.Errorf("%q: %v names no key", tc.name, err)
		}
	}
}

func TestParseHostTakesTheDomain(t *testing.T) {
	if err := DefaultHost().Domain.check(); err != nil {
		t.Errorf("the default: %v", err)
	}
	h, err := ParseHost([]byte("WS_DOMAIN: example.com\n"))
	if err != nil || h.Domain.Name != "example.com" {
		t.Errorf("ParseHost = %+v, %v, want example.com", h.Domain, err)
	}
	if _, err := ParseHost([]byte("WS_DOMAIN: example\n")); err == nil || !strings.Contains(err.Error(), "WS_DOMAIN") {
		t.Errorf("ParseHost of one label = %v, want WS_DOMAIN refused", err)
	}
}
