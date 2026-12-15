package vpn

import (
	"bytes"
	"encoding/base64"
	"encoding/xml"
	"fmt"
	"strings"
)

// dict is a plist's dictionary, whose keys keep the order they are given in.
type dict []entry

type entry struct {
	key   string
	value any
}

// plist writes top as an XML plist. A value is a string, an int, a bool, bytes, a dict, or an array
// of strings or of dicts.
func plist(top dict) []byte {
	var b bytes.Buffer
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
`)
	write(&b, top, 0)
	b.WriteString("</plist>\n")
	return b.Bytes()
}

func write(b *bytes.Buffer, v any, depth int) {
	indent := strings.Repeat("\t", depth)
	switch v := v.(type) {
	case string:
		b.WriteString(indent + "<string>" + escape(v) + "</string>\n")
	case int:
		fmt.Fprintf(b, "%s<integer>%d</integer>\n", indent, v)
	case bool:
		fmt.Fprintf(b, "%s<%t/>\n", indent, v)
	case []byte:
		b.WriteString(indent + "<data>" + base64.StdEncoding.EncodeToString(v) + "</data>\n")
	case dict:
		b.WriteString(indent + "<dict>\n")
		for _, e := range v {
			b.WriteString(indent + "\t<key>" + escape(e.key) + "</key>\n")
			write(b, e.value, depth+1)
		}
		b.WriteString(indent + "</dict>\n")
	case []string:
		b.WriteString(indent + "<array>\n")
		for _, s := range v {
			write(b, s, depth+1)
		}
		b.WriteString(indent + "</array>\n")
	case []dict:
		b.WriteString(indent + "<array>\n")
		for _, d := range v {
			write(b, d, depth+1)
		}
		b.WriteString(indent + "</array>\n")
	default:
		panic(fmt.Sprintf("vpn: a plist takes no %T", v))
	}
}

func escape(s string) string {
	var b strings.Builder
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}
