package values

import (
	"strings"

	"github.com/zadykian/ws/internal/etcws"
)

// ServersDir returns the servers' directory, which holds a directory a server: WS_SERVERS, a path
// from / as a unit's command gets it, else /etc/ws/servers, root's.
func ServersDir(getenv func(string) string, pwd string) string {
	switch dir := getenv("WS_SERVERS"); {
	case dir == "":
		return etcws.Dir + "/servers"
	case strings.HasPrefix(dir, "/"):
		return dir
	default:
		return pwd + "/" + dir
	}
}
