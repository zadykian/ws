package caddy

// TokenVar is the secret input of the token that writes the DNS records of the host's zone.
const TokenVar = "WS_DNS_TOKEN" //nolint:gosec // the name of the input, never its value
