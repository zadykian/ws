package values

import "fmt"

// ikewardSet reports whether c holds the ikeward keys. ikewardPairs has checked that they come
// together, so the resolver, which is never blanks alone, stands for all three.
func (c Conf) ikewardSet() bool { return c.IkewardDNS != "" }

// ikewardClashes refuses a second VPN.
func ikewardClashes(c Conf, o Sibling) []Error {
	var errs []Error
	if c.ikewardSet() && o.Conf.ikewardSet() {
		errs = append(errs, Error{Msg: fmt.Sprintf(
			"WS_IKEWARD_DNS names a VPN, as server %s's does: ikeward serves one server's profile", o.Name)})
	}
	return errs
}
