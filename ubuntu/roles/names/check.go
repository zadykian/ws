// Package names reads the host's answers to the names under HOST.internal, as a device of the
// tailnet gets them. ws ubuntu host names check runs it, as the doctor's check names does.
package names

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"slices"
	"time"
)

// Probe is the label of the name under the zone that Check asks, beside the zone's own name.
const Probe = "ws-names-check"

// lameReferral is the text of Go's error for an empty answer that sets neither AA nor RA.
const lameReferral = "lame referral"

// Check asks server for the names of host's zone, each query within wait. It wants an A of at for
// HOST.internal and a name under it, and an empty answer to an AAAA. A name outside the zone must
// give no address, as the host forwards nothing. It returns a line for each answer that differs.
func Check(ctx context.Context, host string, at netip.Addr, server netip.AddrPort, wait time.Duration) []string {
	r := &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
		var d net.Dialer
		return d.DialContext(ctx, network, server.String())
	}}
	lookup := func(network, name string) ([]netip.Addr, error) {
		ctx, cancel := context.WithTimeout(ctx, wait)
		defer cancel()
		return r.LookupNetIP(ctx, network, name)
	}
	zone := host + ".internal"
	var problems []string
	for _, name := range []string{zone, Probe + "." + zone} {
		got, err := lookup("ip4", name+".")
		switch {
		case err != nil:
			problems = append(problems, fmt.Sprintf("the A of %s at %s: %s", name, server, reason(err)))
		case !slices.Equal(got, []netip.Addr{at}):
			problems = append(problems, fmt.Sprintf("the A of %s is %v, not %s", name, got, at))
		}
	}
	// A name of the zone holds no AAAA. Go's resolver gives the empty answer as not found, or as a
	// lame referral where it sets neither AA nor RA.
	if got, err := lookup("ip6", zone+"."); err == nil {
		problems = append(problems, fmt.Sprintf("the AAAA of %s is %v, not empty", zone, got))
	} else if dnsErr := (*net.DNSError)(nil); !errors.As(err, &dnsErr) || !dnsErr.IsNotFound && dnsErr.Err != lameReferral {
		problems = append(problems, fmt.Sprintf("the AAAA of %s at %s: %s, not an empty answer", zone, server, reason(err)))
	}
	if got, err := lookup("ip4", "github.com."); err == nil {
		problems = append(problems, fmt.Sprintf("github.com, outside %s, gives %v: the host forwards names it should refuse", zone, got))
	}
	return problems
}

// reason is the resolver's error less its lookup's words, which name the system's resolver and not
// the server that Check asked.
func reason(err error) string {
	if dnsErr := (*net.DNSError)(nil); errors.As(err, &dnsErr) {
		return dnsErr.Err
	}
	return err.Error()
}
