package values

import (
	"reflect"
	"testing"
)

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
	c, _ := Parse("")
	v := reflect.ValueOf(c)
	known := map[string]bool{}
	for i := range v.NumField() {
		name := v.Type().Field(i).Tag.Get("yaml")
		known[name] = true
		_, unset := unsetByDefault[name]
		switch empty := v.Field(i).String() == ""; {
		case empty && !unset:
			t.Errorf("%s has no default: give it one, or say in unsetByDefault why none", name)
		case !empty && unset:
			t.Errorf("%s has a default, but unsetByDefault lists it", name)
		}
	}
	for name := range unsetByDefault {
		if !known[name] {
			t.Errorf("unsetByDefault lists %s, which is no key", name)
		}
	}
}
