package caddy

import "github.com/zadykian/ws/engine/core/kind"

const (
	// TokenVar is the secret input of the token that writes the DNS records of the host's zone.
	TokenVar = "WS_DNS_TOKEN" //nolint:gosec // the name of the input, never its value
	// TokenPath is the sealed token, without which Caddy stays off.
	TokenPath = kind.SealedDir + "/ws-dns-token"
)
