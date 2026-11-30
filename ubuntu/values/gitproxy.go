package values

import (
	"regexp"
	"strings"
)

// notKey matches each run of characters other than letters, digits, ., _ and -.
var notKey = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

// GitServerKey returns the key that names a git server's URL, a table of WS_GIT_TOKENS: the URL
// without its scheme, each run of other characters as _. A shell takes it as is. git's credential
// program takes it, and the host's git proxy routes /KEY/ by it.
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
