package otelcol_test

import (
	"bytes"
	"testing"
	"text/template"

	"github.com/zadykian/ws/ubuntu/values"
)

// renderedSpec is units.toml.tmpl filled with a host's default values, as the check's bridge
// address needs.
func renderedSpec(t *testing.T) []byte {
	v, err := values.ParseHost(nil)
	if err != nil {
		t.Fatal(err)
	}
	tmpl, err := template.New("units.toml.tmpl").Funcs(template.FuncMap{"side": func() string { return "host" }}).Parse(string(specText(t, "units.toml.tmpl")))
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := tmpl.Execute(&out, v); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}
