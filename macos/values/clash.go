package values

import (
	"fmt"
	"strings"
)

// clashes returns a refusal for a cable that another server names too. It refuses c's slot where
// another holds it, and a port that another takes behind the same router. Both servers refuse until
// one changes. So no order of servers decides which does.
func clashes(c Conf, others []Sibling) []Error {
	var errs []Error
	for _, o := range others {
		errs = append(errs, slotClashes(c, o)...)
		errs = append(errs, portClashes(c, o)...)
		if c.CableService != "" && o.Conf.CableService != "" {
			errs = append(errs, Error{Msg: fmt.Sprintf(
				"WS_CABLE_SERVICE is server %s's too: set it for one server alone", o.Name)})
		}
	}
	return errs
}

// slotClashes returns a refusal where c holds o's slot: each host's guests are the subnet of its
// own.
func slotClashes(c Conf, o Sibling) []Error {
	if c.HostSlot() != o.Conf.HostSlot() {
		return nil
	}
	return []Error{{Msg: fmt.Sprintf("WS_SLOT=%d is server %s's too: give each server its own",
		c.HostSlot(), o.Name)}}
}

// portClashes returns a refusal where c's router port is o's too, behind the same
// WS_PUBLIC_ADDRESS, whatever its case: a name on the internet has none.
func portClashes(c Conf, o Sibling) []Error {
	if c.PublicAddress == "" || c.PublicSSHPort == "" ||
		!strings.EqualFold(c.PublicAddress, o.Conf.PublicAddress) || c.PublicSSHPort != o.Conf.PublicSSHPort {
		return nil
	}
	return []Error{{Msg: fmt.Sprintf(
		"WS_PUBLIC_SSH_PORT=%s is server %s's too, behind WS_PUBLIC_ADDRESS %s: "+
			"give each server its own", c.PublicSSHPort, o.Name, c.PublicAddress)}}
}
