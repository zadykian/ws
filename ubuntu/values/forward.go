package values

import (
	"regexp"
	"strings"
)

// notKey matches each run of characters other than letters, digits, ., _ and -.
var notKey = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

// GitServerKey returns the key that names a git server's URL, a table of WS_GIT_TOKENS: the URL
// without its scheme, each run of other characters as _. A shell takes it as is. git's credential
// program takes it, and the host's forwarder routes /KEY/ by it.
func GitServerKey(url string) string {
	return notKey.ReplaceAllString(strings.TrimPrefix(url, "https://"), "_")
}
