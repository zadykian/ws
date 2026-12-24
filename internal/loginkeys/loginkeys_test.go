package loginkeys_test

import (
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/zadykian/ws/engine/core/check"
	"github.com/zadykian/ws/internal/loginkeys"
)

const keyA = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAICH5pNfWuuxyJlL78uxP6bArxz974NMiWW7FRsuSz1d3"

// The prints are those that ssh-keygen -l gave for each device's own key.
func TestDefaultHoldsBothDevices(t *testing.T) {
	t.Parallel()
	want := map[string]string{
		"yubikey-5c-nano": "SHA256:ny1pKDrKA3SGKzIYaQMN0UxAIuewGAQMR8GG8jaS2lI",
		"rex-ipad":        "SHA256:AzofcA/y+7zQQNOuGNEsy6gl7xfeSbBF3pfeTqqhu6I",
	}
	list := loginkeys.Default()
	for _, k := range list {
		key, err := check.LoginKey(k.Line)
		if err != nil || key.Fingerprint() != want[k.Name] || k.Card != (k.Name == "yubikey-5c-nano") {
			t.Errorf("%s: %s, %v, card %t; want %s", k.Name, key.Fingerprint(), err, k.Card, want[k.Name])
		}
	}
	if len(list) != len(want) {
		t.Errorf("%d keys, want %d", len(list), len(want))
	}
}

// The host writes the list for a guest to read, so its text reads back as the same list.
func TestAListReadsBackFromItsText(t *testing.T) {
	t.Parallel()
	text, err := yaml.Marshal(loginkeys.Default())
	if err != nil {
		t.Fatal(err)
	}
	var got loginkeys.List
	if err := yaml.Unmarshal(text, &got); err != nil || !slices.Equal(got, loginkeys.Default()) {
		t.Errorf("read %+v, %v; want the default of\n%s", got, err, text)
	}
}

func TestAListRefusesWhatNoMachineCouldTake(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		"[]":                             "WS_KEYS is an empty list, which would let no one in",
		"[{key: " + keyA + "}]":          "WS_KEYS, key 1: the key's name is empty",
		"[{name: a/b, key: x}]":          `WS_KEYS, key 1: the key's name "a/b" holds '/'`,
		"[{name: a}]":                    "WS_KEYS, key a: its line holds no public key alone",
		"[{name: a, key: ssh-rsa AAAA}]": "WS_KEYS, key a: its line holds a key whose data does not read",
		`[{name: a, key: "no-pty ` + keyA + `"}]`:                          "with no options",
		"[{name: a, key: " + keyA + "}, {name: A, key: " + keyA + " two}]": "WS_KEYS names two keys A",
	} {
		dec := yaml.NewDecoder(strings.NewReader(in))
		dec.KnownFields(true)
		var got loginkeys.List
		if err := dec.Decode(&got); err == nil || !strings.Contains(err.Error(), want) || got != nil {
			t.Errorf("%s reads as %+v, %v; want %q", in, got, err, want)
		}
	}
}

// A value of the wrong form fails in yaml's words, so the error adds the value's name and its form.
func TestAValueOfTheWrongFormNamesItsRule(t *testing.T) {
	t.Parallel()
	const mend = ": give a list of name and key, or leave nothing after the colon for ws's own keys"
	for in, want := range map[string]string{
		"[" + keyA + "]":                  "cannot unmarshal !!str",
		keyA:                              "cannot unmarshal !!str",
		`""`:                              "cannot unmarshal !!str",
		"{name: a, key: " + keyA + "}":    "cannot unmarshal !!map",
		"[{name: a, line: " + keyA + "}]": "field line not found",
	} {
		dec := yaml.NewDecoder(strings.NewReader(in))
		dec.KnownFields(true)
		var got loginkeys.List
		err := dec.Decode(&got)
		if err == nil || got != nil {
			t.Errorf("%s reads as %+v, %v; want it refused", in, got, err)
			continue
		}
		if text := err.Error(); !strings.HasPrefix(text, "WS_KEYS: ") || !strings.Contains(text, want) || !strings.HasSuffix(text, mend) {
			t.Errorf("%s fails with %q; want WS_KEYS, %q and the mend", in, text, want)
		}
	}
}
