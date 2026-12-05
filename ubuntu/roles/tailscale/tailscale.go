// Package tailscale holds the commands' code of the tailscale role. Its units.toml.tmpl opens
// tailscaled's port, and ws's tailscale up joins a host to the tailnet by an OAuth client's secret.
// See ubuntu/roles/tailscale/README.md.
package tailscale

const (
	// AuthKeyVar is the input that holds the OAuth client's secret. The host's secrets task alone
	// sets it, from fnox, as mise.secrets.toml declares.
	AuthKeyVar = "WS_TAILSCALE_AUTHKEY"
	// Tag is the tag that a host's node joins under, which the policy's tagOwners names.
	Tag = "tag:ws-host"

	// binary is the package's client.
	binary = "/usr/bin/tailscale"
)
