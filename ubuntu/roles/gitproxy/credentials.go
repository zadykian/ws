// Package gitproxy is the gitproxy role: the host's git proxy, which adds the host's tokens to each
// guest's calls to GitHub. Its daemon is in daemon.
package gitproxy

// The credentials that the service loads from /etc/credstore.encrypted by name, as the secrets role
// seals them.
const (
	GitHubAppKey = "ws-github-app-private-key"
	ReviewAppKey = "ws-github-review-app-private-key"
	GitTokens    = "ws-git-tokens" //nolint:gosec // G101: a credential's name, no value
)

// AppKeyVar is the host's secret input that holds the GitHub App's private key, whole: its PEM has
// newlines. The secrets role seals it as GitHubAppKey.
const AppKeyVar = "WS_GITHUB_APP_PRIVATE_KEY"

// ReviewAppKeyVar is the host's secret input that holds the reviewer App's private key, whole.
const ReviewAppKeyVar = "WS_GITHUB_REVIEW_APP_PRIVATE_KEY"

// Reviewer is the service's variable that names the guest of WS_REVIEW, whose calls take the
// reviewer App's token alone. The name, not the key's presence, decides: a reviewer with an empty
// input would act as the author.
const Reviewer = "WS_GIT_PROXY_REVIEWER"

// Allow is the service's variable that names the ranges the git proxy dials though private. They
// are the VPN's floors, where a server of git's may stand.
const Allow = "WS_GIT_PROXY_ALLOW"
