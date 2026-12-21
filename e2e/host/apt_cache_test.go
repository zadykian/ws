package host

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/zadykian/ws/internal/e2e"
)

const (
	// aptCacheLog is apt-cacher-ng's log of the requests it served.
	aptCacheLog = "/var/log/apt-cacher-ng/apt-cacher.log"
	// aptCacheExpire is the expiry page of acng's report, which asks for the password.
	aptCacheExpire = "http://127.0.0.1:3142/acng-report.html?doExpire=Start+Expiration&abortOnErrors=aOe"
)

// aptCacheHit matches acng's line of main's request for libxdamage1, a guest's package alone,
// devtools'. acng logs |O| for a hit and a miss, so a run that restored the store passes too.
// Only a remapped request's path starts with uburep/. Each client is 127.0.0.1.
var aptCacheHit = regexp.MustCompile(`\|O\|[0-9]+\|127\.0\.0\.1\|uburep/pool/main/libx/libxdamage/libxdamage1_[^|]+\.deb$`)

// aptCache checks the host's apt cache after its first setup: acng on the loopback alone, the host's
// probe, and main's devices. They connect to the cache and to the git proxy as main's id
// (ubuntu/roles/incus/README.md#the-links-to-the-git-proxy). Only gh's socket takes an owner.
func aptCache(t *testing.T) {
	first, err := firstBackend("/etc/apt-cacher-ng/backends_ubuntu")
	e2e.Fatal(t, err)
	e2e.Check(t, "acng listens on the loopback alone", listening(3142, "127.0.0.1:3142"))
	e2e.Check(t, "the host's probe names the cache for its first backend",
		detects(strings.TrimSuffix(first, "/")+"/dists/", "http://127.0.0.1:3142"))
	e2e.Check(t, "the host's probe names no cache for another host", detects("http://deb.debian.org/debian/", "DIRECT"))
	e2e.Check(t, "the expiry page asks for the password",
		printing("401", "curl", "--silent", "--output", "/dev/null", "--write-out", "%{http_code}", aptCacheExpire))
	e2e.Check(t, "main's device apt-cache connects as its id, to its socket", forwards("apt-cache",
		"tcp:127.0.0.1:3142", "unix:"+guestDir+"/apt-cache.sock", "900001", "900001", "", "", ""))
	e2e.Check(t, "main's apt cache socket listens, open to all and root's", func(ctx context.Context) error {
		if err := e2e.Run(ctx, "systemctl", "is-active", "--quiet", "ws-apt-cache@main.socket").Exits(0); err != nil {
			return err
		}
		return statIs(guestDir+"/apt-cache.sock", "666 0 0")(ctx)
	})
	e2e.Check(t, "main's packages came through the cache", fileMatches(aptCacheLog, aptCacheHit))
	e2e.Check(t, "main's device git-proxy-gh connects as its id, its socket root's at 0600", forwards("git-proxy-gh",
		"unix:/var/lib/ws/handles/git-proxy-gh.sock", "unix:"+guestDir+"/git-proxy-gh.sock", "900001", "900001", "0", "0", "0600"))
	e2e.Check(t, "main's device git-proxy-git listens on git's port and connects as its id", forwards("git-proxy-git",
		"tcp:127.0.0.1:14380", "unix:"+guestDir+"/git-proxy-git.sock", "900001", "900001", "", "", ""))
}

// firstBackend gives the first mirror that acng's list of backends names: the first field of its
// first line that holds one and is no comment, or nothing.
func firstBackend(file string) (string, error) {
	list, err := os.ReadFile(file) //nolint:gosec // acng's list, which the case names
	if err != nil {
		return "", err
	}
	for line := range strings.Lines(string(list)) {
		if fields := strings.Fields(line); len(fields) > 0 && !strings.HasPrefix(fields[0], "#") {
			return fields[0], nil
		}
	}
	return "", nil
}

// detects is a case whose host's probe of the cache prints want for the URI, run as apt runs it.
func detects(uri, want string) func(context.Context) error {
	return printing(want, "runuser", "-u", "_apt", "--", "/usr/local/sbin/ws-apt-cache-detect", uri)
}

// forwards is a case whose device of main has the values of a forward's keys, in their order.
func forwards(device, listen, connect, uid, gid, ownerUID, ownerGID, mode string) func(context.Context) error {
	return devices("main", device, "listen", listen, "connect", connect, "security.uid", uid, "security.gid", gid,
		"uid", ownerUID, "gid", ownerGID, "mode", mode)
}

// fileMatches is a case whose file holds a line that matches re.
func fileMatches(file string, re *regexp.Regexp) func(context.Context) error {
	return func(context.Context) error {
		text, err := os.ReadFile(file) //nolint:gosec // a file that the case names, as acng's log
		if err != nil {
			return err
		}
		for line := range strings.Lines(string(text)) {
			if re.MatchString(strings.TrimSuffix(line, "\n")) {
				return nil
			}
		}
		return fmt.Errorf("%s holds no line that matches %s", file, re)
	}
}
