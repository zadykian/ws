package values

import (
	"fmt"
	"strconv"

	"github.com/zadykian/ws/engine/core/check"
	"github.com/zadykian/ws/internal/slot"
)

// Conf is values.yml's settings, each key's value as the file writes it, with the default of a key
// that is missing or empty. Strings keep a 0x1 or a date as written, so that its check refuses it.
type Conf struct {
	Slot          string `yaml:"WS_SLOT"`
	PublicAddress string `yaml:"WS_PUBLIC_ADDRESS"`
	PublicSSHPort string `yaml:"WS_PUBLIC_SSH_PORT"`
}

// HostSlot gives the slot that c.Slot names, the host's. ReadFleet has checked it, and an empty one
// is slot 0.
func (c Conf) HostSlot() slot.Slot {
	s, _ := slot.Parse(c.Slot)
	return s
}

// defaults sets each empty key whose default is not empty to its default. The public address and
// port have none, as each is a home router's or a provider's.
func (c *Conf) defaults() {
	if c.Slot == "" {
		c.Slot = "0"
	}
}

// forms refuses each value of the wrong form, but no empty one.
func (c Conf) forms() []Error {
	_, slotReads := slot.Parse(c.Slot)
	var errs []Error
	for _, k := range []struct {
		name, value string
		ok          bool
		form        string
	}{
		{"WS_SLOT", c.Slot, slotReads, "a number from 0 to " + strconv.Itoa(slot.Last)},
		{"WS_PUBLIC_ADDRESS", c.PublicAddress, check.Name(c.PublicAddress), "a host name or an IPv4 address"},
		{"WS_PUBLIC_SSH_PORT", c.PublicSSHPort, check.Port(c.PublicSSHPort), "a port, 1 to 65535"},
	} {
		if k.value != "" && !k.ok {
			errs = append(errs, Error{Key: k.name, Msg: fmt.Sprintf("%s=%q is not %s", k.name, k.value, k.form)})
		}
	}
	return errs
}
