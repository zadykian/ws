// Package ikewardinstall holds the VPN profile's secret inputs, which each client of the profile
// reads, and the binary and the arguments of ikeward's install.
package ikewardinstall

import (
	"encoding/base64"
	"fmt"
	"strings"
)

// Binary is where ikeward goes: install refuses to run as any other program.
const Binary = "/usr/local/sbin/ikeward"

// The secret inputs of the profile, shared values of the secrets that a host's profile may
// override. The .p12 is binary, so its input holds it in base64.
const (
	P12Var      = "WS_VPN_P12"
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

// DecodeP12 reads the .p12 from P12Var's text. An error names the input alone, never its value.
func DecodeP12(text string) ([]byte, error) {
	// base64 without -w0 wraps its lines, so the decode drops any space between them.
	p12, err := base64.StdEncoding.DecodeString(strings.Join(strings.Fields(text), ""))
	if err != nil {
		return nil, fmt.Errorf("%s is not the .p12 in base64: %w", P12Var, err)
	}
	return p12, nil
}

// Args are install's arguments, for the profile's files at base, less the extension, and the
// remote network's values. --probe stays ikeward's default, the first domain. --mobileconfig is
// left out: ikeward reads it only where neither file holds the CA, and ikev2setup.sh puts the CA
// in the .p12. The password goes on standard input, never here.
func Args(base, dns string, domains, floors []string) []string {
	args := []string{"install", "--p12", base + ".p12", "--sswan", base + ".sswan", "--dns", dns}
	for _, d := range domains {
		args = append(args, "--domain="+d)
	}
	for _, f := range floors {
		args = append(args, "--floor="+f)
	}
	return args
}
