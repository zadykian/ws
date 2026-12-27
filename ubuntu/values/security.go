package values

import (
	"fmt"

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

// keysCheck refuses WS_KEYS in a guest's own file, whatever its value: a host and its guests take
// one list.
func (h Host) keysCheck() error {
	for _, g := range h.Incus.Guests {
		if g.namesKeys {
			err := fmt.Errorf("%s holds WS_KEYS, which the host writes: take it out, and set it in the host's file", g.File())
			return &FileError{Err: err, Mend: "edit " + g.File() + " by hand"}
		}
	}
	return nil
}

// loginKeys is the host's WS_KEYS as each guest's copy takes it, ws's own list whole where the host
// sets none. So the host's ws alone says which keys a guest takes.
func (h Host) loginKeys() (string, error) {
	keys, err := yaml.Marshal(map[string]loginkeys.List{"WS_KEYS": h.Security.LoginKeys()})
	return string(keys), err
}
