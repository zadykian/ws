// Package tailscale joins a host to the tailnet by an OAuth client's secret, and keeps its node's
// settings. See ubuntu/roles/tailscale/README.md.
package tailscale

const (
	// AuthKeyVar is the input that holds the OAuth client's secret, which the host's secrets task
	// alone sets.
	AuthKeyVar = "WS_TAILSCALE_AUTHKEY"

	// binary is the package's client.
	binary = "/usr/bin/tailscale"
)
