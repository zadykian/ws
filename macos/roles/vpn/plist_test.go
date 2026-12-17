package vpn

import (
	"bytes"
	"encoding/base64"
	"encoding/xml"
	"strconv"
	"testing"
)

// decode reads an XML plist back into maps, slices, strings, ints, bools and bytes.
func decode(t *testing.T, data []byte) any {
	t.Helper()
	d := xml.NewDecoder(bytes.NewReader(data))
	d.Strict = true
	for {
		tok, err := d.Token()
		if err != nil {
			t.Fatalf("no plist: %v", err)
		}
		if s, ok := tok.(xml.StartElement); ok && s.Name.Local == "plist" {
			return value(t, d, next(t, d))
		}
	}
}

// next is the next start of an element, past text and comments.
func next(t *testing.T, d *xml.Decoder) xml.StartElement {
	t.Helper()
	for {
		tok, err := d.Token()
		if err != nil {
			t.Fatal(err)
		}
		if s, ok := tok.(xml.StartElement); ok {
			return s
		}
	}
}

func value(t *testing.T, d *xml.Decoder, s xml.StartElement) any {
	t.Helper()
	switch s.Name.Local {
	case "dict":
		m := map[string]any{}
		for {
			tok, err := d.Token()
			if err != nil {
				t.Fatal(err)
			}
			if _, ok := tok.(xml.EndElement); ok {
				return m
			}
			k, ok := tok.(xml.StartElement)
			if !ok {
				continue
			}
			var key string
			if err := d.DecodeElement(&key, &k); err != nil || k.Name.Local != "key" {
				t.Fatalf("a dict holds %s where a key was due: %v", k.Name.Local, err)
			}
			m[key] = value(t, d, next(t, d))
		}
	case "array":
		var a []any
		for {
			tok, err := d.Token()
			if err != nil {
				t.Fatal(err)
			}
			if _, ok := tok.(xml.EndElement); ok {
				return a
			}
			if e, ok := tok.(xml.StartElement); ok {
				a = append(a, value(t, d, e))
			}
		}
	case "true", "false":
		if err := d.Skip(); err != nil {
			t.Fatal(err)
		}
		return s.Name.Local == "true"
	}
	var text string
	if err := d.DecodeElement(&text, &s); err != nil {
		t.Fatal(err)
	}
	switch s.Name.Local {
	case "integer":
		n, err := strconv.Atoi(text)
		if err != nil {
			t.Fatal(err)
		}
		return n
	case "data":
		b, err := base64.StdEncoding.DecodeString(text)
		if err != nil {
			t.Fatal(err)
		}
		return b
	case "string":
		return text
	}
	t.Fatalf("a plist holds no <%s>", s.Name.Local)
	return nil
}

// payloads are the profile's payloads by their type.
func payloads(t *testing.T, top map[string]any) map[string]map[string]any {
	t.Helper()
	by := map[string]map[string]any{}
	content, _ := top["PayloadContent"].([]any)
	for _, p := range content {
		m, _ := p.(map[string]any)
		by[m["PayloadType"].(string)] = m
	}
	return by
}

func TestAPlistEscapesItsText(t *testing.T) {
	t.Parallel()
	data := plist(dict{{"a<b", "x & \"y\""}, {"n", []string{"<"}}})
	top, _ := decode(t, data).(map[string]any)
	if top["a<b"] != "x & \"y\"" || top["n"].([]any)[0] != "<" {
		t.Errorf("decoded %v from\n%s", top, data)
	}
}
