package ikeward

// Binary is where ikeward goes: install refuses to run as any other program.
const Binary = "/usr/local/sbin/ikeward"

// The secret inputs of the profile, shared values of the secrets that a host's profile may
// override. The .sswan holds the client's key, in local.p12.
const (
	SswanVar    = "WS_VPN_SSWAN"
	PasswordVar = "WS_VPN_PASSWORD"
)

// The VPN's plain values, shared values of the secrets too. They are the remote network's resolver,
// the domains whose names go to it, and the floors, the ranges kept off the uplink. A list is split
// by blanks.
const (
	DNSVar     = "WS_VPN_DNS"
	DomainsVar = "WS_VPN_DOMAINS"
	FloorsVar  = "WS_VPN_FLOORS"
)

// Inputs are the VPN's secret inputs, which serve a host whose WS_VPN_ENABLED is true alone.
var Inputs = []string{SswanVar, PasswordVar, DNSVar, DomainsVar, FloorsVar}

// Args are install's arguments, for the .sswan's path and the remote network's values. --probe
// stays ikeward's default, the first domain. --mobileconfig is left out, as ikev2setup.sh puts the
// CA in the .p12 that the .sswan holds. The password goes on standard input, never here.
func Args(sswan, dns string, domains, floors []string) []string {
	args := []string{"install", "--sswan", sswan, "--dns", dns}
	for _, d := range domains {
		args = append(args, "--domain="+d)
	}
	for _, f := range floors {
		args = append(args, "--floor="+f)
	}
	return args
}
