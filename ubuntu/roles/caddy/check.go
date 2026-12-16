package caddy

import (
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"net/netip"
	"slices"
	"time"
)

const (
	// Probe is the label of the name under the zone that Check asks for, which no machine holds.
	Probe = "ws-check"
	// minLeft is the life that a served certificate keeps. Caddy renews with a third of the life
	// left, 30 days of 90 or 15 of 45, so one with less tells of renewals that fail.
	minLeft = 10 * 24 * time.Hour
)

// Check asks server for the certificate of a name under zone, as a device's browser does, within
// wait. It wants the names *.ZONE alone, and minLeft of life at now. It returns a line for each
// fault.
func Check(ctx context.Context, zone string, server netip.AddrPort, now time.Time, wait time.Duration) []string {
	ctx, cancel := context.WithTimeout(ctx, wait)
	defer cancel()
	d := tls.Dialer{NetDialer: &net.Dialer{}, Config: &tls.Config{
		ServerName:         Probe + "." + zone,
		InsecureSkipVerify: true, //nolint:gosec // CI's CA is staging, which no machine trusts, and nothing is sent
	}}
	conn, err := d.DialContext(ctx, "tcp", server.String())
	if err != nil {
		return []string{fmt.Sprintf("no certificate of *.%s at %s: %v", zone, server, err)}
	}
	defer conn.Close() //nolint:errcheck // nothing was written
	leaf := conn.(*tls.Conn).ConnectionState().PeerCertificates[0]
	var problems []string
	if want := []string{"*." + zone}; !slices.Equal(leaf.DNSNames, want) {
		problems = append(problems, fmt.Sprintf("the certificate at %s is of %q, not %q", server, leaf.DNSNames, want))
	}
	if left := leaf.NotAfter.Sub(now); left < minLeft {
		problems = append(problems, fmt.Sprintf("the certificate of *.%s ends on %s, in under %d days: its renewal fails",
			zone, leaf.NotAfter.UTC().Format(time.DateOnly), minLeft/(24*time.Hour)))
	}
	return problems
}
