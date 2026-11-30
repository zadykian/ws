package devtools

// TokenVar is the machine account's token, a secret input of the host's, which the secrets task
// seals for the guests' git proxies. No guest reads it: gh's login there holds a placeholder.
const TokenVar = "WS_GITHUB_TOKEN" //nolint:gosec // G101: a variable's name, no credential
