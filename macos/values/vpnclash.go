package values

import "fmt"

// vpnSet reports whether c holds the VPN's keys. vpnPairs has checked that they come together, so
// the resolver, which is never blanks alone, stands for both.
func (c Conf) vpnSet() bool { return c.IkewardDNS != "" }

// vpnClashes refuses a second VPN.
func vpnClashes(c Conf, o Sibling) []Error {
	var errs []Error
	if c.vpnSet() && o.Conf.vpnSet() {
		errs = append(errs, Error{Msg: fmt.Sprintf(
			"WS_IKEWARD_DNS is server %s's too: set the VPN's keys for one server alone", o.Name)})
	}
	return errs
}
