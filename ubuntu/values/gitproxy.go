package values

import (
	"regexp"
	"strings"
)

var notKey = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

// GitServerKey returns the key of a git server's URL in WS_GIT_TOKENS, which a shell takes as is.
// The key is the URL without its scheme, with one _ for each run of characters that notKey matches.
func GitServerKey(url string) string {
	return notKey.ReplaceAllString(strings.TrimPrefix(url, "https://"), "_")
}

// GitServersFile names each of git's other servers that the VPN's guest reaches through its
// git proxy. The host writes it, and pushes it to that guest, whose git routes each URL by it.
const GitServersFile = "/etc/ws/git-proxy/git-servers.toml"

// GitServers is GitServersFile's form. It holds no token, so that a guest's git may read it.
type GitServers struct {
	Server []GitServer `toml:"server"`
}

// GitServer is a server of WS_GIT_TOKENS: its URL with no trailing /, its key and its username.
type GitServer struct {
	URL      string `toml:"url"`
	Key      string `toml:"key"`
	Username string `toml:"username"`
}
