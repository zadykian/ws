// Package tailscale joins a host to the tailnet by an OAuth client's secret, and keeps its node's
// settings. See ubuntu/roles/tailscale/README.md.
package tailscale

const (
	// binary is the package's client.
	binary = "/usr/bin/tailscale"
)
