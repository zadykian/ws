package values

import "testing"

// unsetByDefault is each key of a server's file whose default is empty, and why. Only the machine
// or its network knows each, and its page tells where to read it.
var unsetByDefault = map[string]string{
	"WS_PUBLIC_ADDRESS":  "a home router's public address, or a cloud VM's name or address",
	"WS_PUBLIC_SSH_PORT": "the router's port that the maintainer forwards, or the provider's",
}

// TestEveryKeyTakesADefaultOrSaysWhyNone holds a new key to a default, or to a line of
// unsetByDefault.
func TestEveryKeyTakesADefaultOrSaysWhyNone(t *testing.T) {
	t.Parallel()
	for _, text := range []string{"", Text("WS_TARGET", "cloud")} {
		c, errs := Lines(text)
		if len(errs) > 0 {
			t.Fatal(errs)
		}
		defaults(t, c)
	}
	for name := range unsetByDefault {
		if _, ok := lookup(name); !ok {
			t.Errorf("unsetByDefault lists %s, which is no key", name)
		}
	}
}

// defaults checks each key of c, a file of no line but its target's, against unsetByDefault.
func defaults(t *testing.T, c Conf) {
	t.Helper()
	for _, k := range keys {
		_, unset := unsetByDefault[k.name]
		switch empty := c.Value(k.name) == ""; {
		case empty && !unset:
			t.Errorf("%s has no default: give it one, or say in unsetByDefault why none", k.name)
		case !empty && unset:
			t.Errorf("%s has a default, but unsetByDefault lists it", k.name)
		}
	}
}
