package values

import (
	"fmt"
	"slices"

	"go.yaml.in/yaml/v3"

	"github.com/zadykian/ws/internal/loginkeys"
)

// Security is roles/security's keys.
type Security struct {
	// Keys are the ssh keys that log root in. Nil, unset, is ws's own list, so that a machine
	// follows the releases. The host writes its list into each guest's copy.
	Keys *loginkeys.List `yaml:"WS_KEYS,omitempty"`
}

// LoginKeys are the keys that log root in.
func (s Security) LoginKeys() loginkeys.List {
	if s.Keys == nil {
		return loginkeys.Default()
	}
	return *s.Keys
}

// KeyLines are LoginKeys as the lines of authorized_keys.
func (s Security) KeyLines() []string { return s.LoginKeys().Lines() }

// hostKeys are the keys of the host's file that the host writes into each guest's copy, whatever
// their values. So a host and its guests take one list of keys, and upgrade at night or not as one.
var hostKeys = []string{"WS_KEYS", nightlyUpgradesKey}

// keysCheck refuses a key of hostKeys in a guest's own file, whatever its value.
func (h Host) keysCheck() error {
	for _, g := range h.Incus.Guests {
		if g.namesHosts != "" {
			err := fmt.Errorf("%s holds %s, which the host writes: take each out, and set it in the host's file", g.File(), g.namesHosts)
			return &FileError{Err: err, Mend: "edit " + g.File() + " by hand"}
		}
	}
	return nil
}

// SetGuest is Set in a guest, which refuses a key of hostKeys: the host's next setup would write
// its own over the guest's.
func SetGuest(data []byte, name, value string) ([]byte, error) {
	if slices.Contains(hostKeys, name) {
		return nil, fmt.Errorf("%s is the host's: set it in the host's file, as the host writes it into this one", name)
	}
	return Set(data, name, value)
}

// loginKeys is the host's WS_KEYS as each guest's copy takes it, ws's own list whole where the host
// sets none. So the host's ws alone says which keys a guest takes.
func (h Host) loginKeys() (string, error) {
	keys, err := yaml.Marshal(map[string]loginkeys.List{"WS_KEYS": h.Security.LoginKeys()})
	return string(keys), err
}
