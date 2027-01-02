package values

import (
	"reflect"
	"strings"
	"testing"
)

// slotForm ends the refusal of a slot of the wrong form.
const slotForm = " is not a number from 0 to 15"

func TestParse(t *testing.T) {
	t.Parallel()
	srv := Conf{Slot: "3", PublicAddress: "r.example", PublicSSHPort: "22"}
	tests := []struct {
		name, text string
		want       Conf
	}{
		{"values", "WS_SLOT: 3\nWS_PUBLIC_ADDRESS: r.example\nWS_PUBLIC_SSH_PORT: 22\n", srv},
		{"quotes", "WS_SLOT: \"3\"\nWS_PUBLIC_ADDRESS: 'r.example'\nWS_PUBLIC_SSH_PORT: \"22\"", srv},
		{"comments", "# a\n\nWS_SLOT: 3 # b\n  # c\n" + way("r.example", "22"), srv},
		{"CRLF line ends", "WS_SLOT: 3\r\nWS_PUBLIC_ADDRESS: r.example\r\nWS_PUBLIC_SSH_PORT: 22\r\n", srv},
		{"markers", "---\nWS_SLOT: 3\n" + way("r.example", "22") + "...\n", srv},
		{"a quoted key", "\"WS_SLOT\": 3\n" + way("r.example", "22"), srv},
		{"a flow map", "{WS_SLOT: 3, WS_PUBLIC_ADDRESS: r.example, WS_PUBLIC_SSH_PORT: 22}\n", srv},
		{"a folded value", "WS_SLOT: >-\n  3\n" + way("r.example", "22"), srv},
		{"no slot", way("r.example", "22"), Conf{Slot: "0", PublicAddress: "r.example", PublicSSHPort: "22"}},
		{"an empty slot", "WS_SLOT:\n" + way("h", "22"), Conf{Slot: "0", PublicAddress: "h", PublicSSHPort: "22"}},
		{"a quoted empty slot", "WS_SLOT: \"\"\n" + way("h", "22"), Conf{Slot: "0", PublicAddress: "h", PublicSSHPort: "22"}},
		{"a null slot", "WS_SLOT: ~\n" + way("h", "22"), Conf{Slot: "0", PublicAddress: "h", PublicSSHPort: "22"}},
	}
	for _, tt := range tests {
		if got, errs := Parse(tt.text); len(errs) != 0 || got != tt.want {
			t.Errorf("%s: %+v, %v; want %+v", tt.name, got, errs, tt.want)
		}
	}
}

// Each text comes with a good way after it, so that what the row names is refused alone.
func TestParseRefusesAKey(t *testing.T) {
	t.Parallel()
	const list = " takes one value, not a list or a table"
	const noText = "the key is no text: write one KEY: value a line"
	tests := []struct {
		name, text string
		want       []Error
	}{
		{"an unknown key", "WS_NOPE: 1\n", []Error{{1, "", `unknown key "WS_NOPE"`}}},
		{"two unknown keys", "WS_HOST: ws\nWS_SLOT: 1\nWS_PORT: 2\n",
			[]Error{{1, "WS_HOST", `unknown key "WS_HOST"`}, {3, "WS_PORT", `unknown key "WS_PORT"`}}},
		{"a lower-case key", "ws_slot: 1\n", []Error{{1, "", `unknown key "ws_slot"`}}},
		{"a key with a blank", "WS SLOT: 1\n", []Error{{1, "", `unknown key "WS SLOT"`}}},
		{"a key with a blank last", "\"WS_SLOT \": 1\n", []Error{{1, "", `unknown key "WS_SLOT "`}}},
		{"a key with a no-break space", "\u00a0WS_SLOT: 1\n", []Error{{1, "", `unknown key "\u00a0WS_SLOT"`}}},
		{"a key of two lines", "\"WS\\nNOPE\": 1\n", []Error{{1, "", `unknown key "WS\nNOPE"`}}},
		{"a null key", "~: 1\n", []Error{{1, "", noText}}},
		{"a number as a key", "5: 1\n", []Error{{1, "", noText}}},
		{"a table as a key", "WS_SLOT: 1\n{a: b}: 5\n", []Error{{2, "", noText}}},
		{"an alias as a key", "&a WS_SLOT: 5\n*a : 6\n", []Error{{2, "", noText}}},
		{"a merge", "<<: {WS_SLOT: 5}\n", []Error{{1, "", noText}}},
		{"a list", "WS_SLOT: [1]\n", []Error{{1, "", "WS_SLOT" + list}}},
		{"a list below its key", "# a\nWS_SLOT:\n- 1\n", []Error{{2, "", "WS_SLOT" + list}}},
		{"a table", "WS_SLOT: {a: b}\n", []Error{{1, "", "WS_SLOT" + list}}},
		{"an unknown key's list", "WS_NOPE: [1]\n", []Error{{1, "", `unknown key "WS_NOPE"`}}},
		{"a list beside an unknown key's", "WS_NOPE: &a [1]\nWS_SLOT: *a\n",
			[]Error{{1, "", `unknown key "WS_NOPE"`}, {2, "", "WS_SLOT" + list}}},
		{"a key twice", "WS_SLOT: 1\nWS_SLOT: 2\n", []Error{{Line: 2, Msg: "WS_SLOT is set already, on line 1"}}},
		{"a slot past the last", "WS_SLOT: 16\n", []Error{{Key: "WS_SLOT", Msg: `WS_SLOT="16"` + slotForm}}},
		{"a slot of two words", "WS_SLOT: 1 2\n", []Error{{Key: "WS_SLOT", Msg: `WS_SLOT="1 2"` + slotForm}}},
		{"an octal slot", "WS_SLOT: 01\n", []Error{{Key: "WS_SLOT", Msg: `WS_SLOT="01"` + slotForm}}},
		{"a hex slot", "WS_SLOT: 0x1\n", []Error{{Key: "WS_SLOT", Msg: `WS_SLOT="0x1"` + slotForm}}},
		{"a date", "WS_SLOT: 2001-01-01\n", []Error{{Key: "WS_SLOT", Msg: `WS_SLOT="2001-01-01"` + slotForm}}},
		{"a literal value", "WS_SLOT: |\n  1\n", []Error{{Key: "WS_SLOT", Msg: `WS_SLOT="1\n"` + slotForm}}},
		{"a quoted null", "WS_SLOT: \"null\"\n", []Error{{Key: "WS_SLOT", Msg: `WS_SLOT="null"` + slotForm}}},
		{"an unknown key and a bad slot", "WS_NOPE: 1\nWS_SLOT: 16\n",
			[]Error{{1, "WS_NOPE", `unknown key "WS_NOPE"`}, {Key: "WS_SLOT", Msg: `WS_SLOT="16"` + slotForm}}},
	}
	for _, tt := range tests {
		if _, errs := Parse(tt.text + way("203.0.113.7", "22022")); !reflect.DeepEqual(errs, tt.want) {
			t.Errorf("%s: errors %+v, want %+v", tt.name, errs, tt.want)
		}
	}
}

// A file that does not read whole gives no value, so its slot is unknown.
func TestParseRefusesAFileWhole(t *testing.T) {
	t.Parallel()
	const second = "the file holds a second YAML document: keep the keys in one"
	for text, want := range map[string]string{
		"WS_SLOT: 1\n---\nWS_SLOT: 2\n":                             second,
		"WS_SLOT: 1\n---\n":                                         second,
		"WS_NOPE: 1\n---\nWS_SLOT: 2\n":                             second,
		"WS_SLOT: 1\n---\n[\n":                                      "not YAML: did not find expected node content" + keyForm,
		"WS_SLOT: a: b\n":                                           "not YAML: mapping values are not allowed in this context" + keyForm,
		"WS_SLOT: 1\nWS_PUBLIC_ADDRESS: [a\n":                       "not YAML: did not find expected ',' or ']'" + keyForm,
		"WS_SLOT: 1\nWS_PUBLIC_ADDRESS: \"a\n":                      "not YAML: found unexpected end of stream" + keyForm,
		"WS_SLOT: 1\nno pair\n":                                     "not YAML: could not find expected ':'" + keyForm,
		"WS_SLOT: 1\n  WS_PUBLIC_SSH_PORT: 22\n":                    "not YAML: mapping values are not allowed in this context" + keyForm,
		"WS_SLOT: 1\nWS_PUBLIC_ADDRESS=h\nWS_PUBLIC_SSH_PORT: 22\n": "not YAML: could not find expected ':'" + keyForm,
		"WS_SLOT: 1\n\t\n":                                          "not YAML: found a tab character that violates indentation" + keyForm,
		"WS_SLOT=1\nWS_PUBLIC_ADDRESS=a\n":                          noKeys,
		"- WS_SLOT: 1\n- WS_PUBLIC_SSH_PORT: 2\n":                   noKeys,
	} {
		c, errs := Parse(text)
		if !reflect.DeepEqual(errs, []Error{{Msg: want}}) || c != (Conf{Slot: "0"}) {
			t.Errorf("%q: %+v, %+v; want %q and no value", text, c, errs, want)
		}
	}
}

func TestParseKeepsTheKeysBesideARefusedOne(t *testing.T) {
	t.Parallel()
	want := Conf{Slot: "3", PublicSSHPort: "22"}
	for _, bad := range []string{"WS_NOPE: 1\n", "WS_PUBLIC_ADDRESS: [a]\n", "WS_PUBLIC_ADDRESS:\n  a: b\n"} {
		for _, text := range []string{bad + "WS_SLOT: 3\nWS_PUBLIC_SSH_PORT: 22\n", "WS_SLOT: 3\nWS_PUBLIC_SSH_PORT: 22\n" + bad} {
			if c, errs := Parse(text); len(errs) != 1 || c != want {
				t.Errorf("%q: %+v, %+v; want %+v and one refusal", text, c, errs, want)
			}
		}
	}
}

func TestParseRefusesAFileWithNoWay(t *testing.T) {
	t.Parallel()
	need := "every server needs WS_PUBLIC_ADDRESS and WS_PUBLIC_SSH_PORT: add "
	tests := []struct{ name, text, key, want string }{
		{"no text", "", "WS_PUBLIC_ADDRESS", "WS_PUBLIC_ADDRESS and WS_PUBLIC_SSH_PORT"},
		{"comments", "# a\n\n  # b\n", "WS_PUBLIC_ADDRESS", "WS_PUBLIC_ADDRESS and WS_PUBLIC_SSH_PORT"},
		{"a marker alone", "---\n", "WS_PUBLIC_ADDRESS", "WS_PUBLIC_ADDRESS and WS_PUBLIC_SSH_PORT"},
		{"port alone", Text("WS_PUBLIC_SSH_PORT", "22022"), "WS_PUBLIC_ADDRESS", "WS_PUBLIC_ADDRESS"},
		{"address alone", Text("WS_PUBLIC_ADDRESS", "203.0.113.7"), "WS_PUBLIC_SSH_PORT", "WS_PUBLIC_SSH_PORT"},
		{"an empty port", way("a.b", ""), "WS_PUBLIC_SSH_PORT", "WS_PUBLIC_SSH_PORT"},
	}
	for _, tt := range tests {
		if _, errs := Parse(tt.text); !reflect.DeepEqual(errs, []Error{{Key: tt.key, Msg: need + tt.want}}) {
			t.Errorf("%s: %+v, want %q", tt.name, errs, need+tt.want)
		}
	}
}

// A refusal of a key's form is one line, whatever the value holds.
func TestParseRefusesAValueOfLinesOnOneLine(t *testing.T) {
	t.Parallel()
	_, errs := Parse("WS_PUBLIC_SSH_PORT: 22\nWS_PUBLIC_ADDRESS: |\n  a.example\n  b.example\n")
	if len(errs) != 1 || strings.Contains(errs[0].Msg, "\n") {
		t.Errorf("errors %+v, want one of one line", errs)
	}
}
