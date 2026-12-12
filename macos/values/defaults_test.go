package values

import "testing"

// unsetByDefault is each key of a server's file whose default is empty, and why. Only the machine
// or its network knows each, and its page tells where to read it.
var unsetByDefault = map[string]string{
	"WS_REMOTE":          "a cloud VM's name or address, which its provider gives",
	"WS_IKEWARD_DNS":     "the VPN's resolver, which only its profile knows",
	"WS_IKEWARD_DOMAINS": "the VPN's domains, which only its profile knows",
	"WS_IKEWARD_FLOORS":  "the VPN's ranges, which only its profile knows",
	"WS_CABLE_SERVICE":   "the Mac's adapter, as networksetup names it",
	"WS_CABLE_INTERFACE": "the host's port, as ip link names it",
}

// TestEveryKeyTakesADefaultOrSaysWhyNone holds a new key to a default, or to a line of
// unsetByDefault. A cloud VM's file shows WS_REMOTE_SSH_PORT's, which the LAN's way takes none of.
func TestEveryKeyTakesADefaultOrSaysWhyNone(t *testing.T) {
	lan, errs := Lines("")
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	cloud, errs := Lines(Text("WS_TARGET", "cloud"))
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	for _, k := range keys {
		c := lan
		if k.name == "WS_REMOTE_SSH_PORT" {
			c = cloud
		}
		_, unset := unsetByDefault[k.name]
		switch empty := c.Value(k.name) == ""; {
		case empty && !unset:
			t.Errorf("%s has no default: give it one, or say in unsetByDefault why none", k.name)
		case !empty && unset:
			t.Errorf("%s has a default, but unsetByDefault lists it", k.name)
		}
	}
	for name := range unsetByDefault {
		if _, ok := lookup(name); !ok {
			t.Errorf("unsetByDefault lists %s, which is no key", name)
		}
	}
}
