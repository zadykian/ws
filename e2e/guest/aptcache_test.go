package guest

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/zadykian/ws/internal/e2e"
)

// cache is the host's apt cache, which main reaches by its device, on its loopback.
const cache = "http://127.0.0.1:3142"

// aptCache checks that the cache serves Ubuntu's archive to main alone, takes no CONNECT, and
// refuses the expiry page that its password shuts.
func aptCache(t *testing.T) {
	t.Helper()
	release, err := os.ReadFile("/etc/os-release")
	e2e.Fatal(t, err)
	e2e.Check(t, "main's probe names the cache for Ubuntu's archive", printing(cache,
		"runuser", "-u", "_apt", "--", "/usr/local/sbin/ws-apt-cache-detect", "http://archive.ubuntu.com/ubuntu/dists/"))
	e2e.Check(t, "the cache serves Ubuntu's archive to main",
		status("200", "http://archive.ubuntu.com/ubuntu/dists/"+codename(string(release))+"/InRelease"))
	e2e.Check(t, "the cache refuses another host", status("403", "http://deb.debian.org/debian/dists/stable/InRelease"))
	e2e.Check(t, "the cache refuses the host's bridge", status("403", "http://10.99.16.1/"))
	e2e.Check(t, "the cache refuses CONNECT", refused("curl", "--silent", "--fail", "--max-time", "10", "--proxytunnel",
		"-x", cache, "https://archive.ubuntu.com/ubuntu/"))
	// The page is the cache's own, so the request goes to it and not through it: as a proxy, it
	// answers 403 for its own address.
	e2e.Check(t, "the cache refuses the expiry to main", printing("401", "curl", "--silent", "--max-time", "10",
		"--output", "/dev/null", "--write-out", "%{http_code}", cache+"/acng-report.html?doExpire=Start+Expiration&abortOnErrors=aOe"))
}

// status is a case whose request through the cache answers the HTTP status want.
func status(want, url string) func(context.Context) error {
	return printing(want, "curl", "--silent", "--max-time", "10", "--output", "/dev/null", "--write-out", "%{http_code}",
		"-x", cache, url)
}

// codename gives the VERSION_CODENAME of os-release's text, less its quotes.
func codename(release string) string {
	for line := range strings.Lines(release) {
		if v, ok := strings.CutPrefix(strings.TrimSuffix(line, "\n"), "VERSION_CODENAME="); ok {
			return strings.Trim(v, `"'`)
		}
	}
	return ""
}
