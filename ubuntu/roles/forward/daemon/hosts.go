package daemon

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// TokenHosts are GitHub's hosts that get the token. No other host ever does.
var TokenHosts = []string{"api.github.com", "github.com", "gist.github.com", "uploads.github.com"}

// githubPaths are the first parts of a path on git's loopback that lead to GitHub, with its token.
var githubPaths = []string{"github.com", "gist.github.com"}

// actionsResults are the N of productionresultssaN.blob.core.windows.net, where Actions' logs and
// artifacts redirect. `gh api meta` listed them in domains.actions_inbound on 2026-11-29. Not
// *.core.windows.net: any tenant of Azure's sits there.
var actionsResults = [][2]int{{0, 19}, {30, 49}, {100, 199}}

// hostName is a DNS name in lower case, which a Host must be before any list reads it.
var hostName = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)+$`)

// resultsName is an Actions' store of results, its N apart.
var resultsName = regexp.MustCompile(`^productionresultssa(0|[1-9][0-9]*)\.blob\.core\.windows\.net$`)

// takesToken reports whether host gets the token.
func takesToken(host string) bool { return slices.Contains(TokenHosts, host) }

// open reports whether the forwarder passes a call to host with no token. Such are codeload's
// archives, any host under githubusercontent.com, and Actions' stores of results.
func open(host string) bool {
	if !hostName.MatchString(host) {
		return false
	}
	if host == "codeload.github.com" || strings.HasSuffix(host, ".githubusercontent.com") {
		return true
	}
	m := resultsName.FindStringSubmatch(host)
	if m == nil {
		return false
	}
	n, err := strconv.Atoi(m[1])
	return err == nil && slices.ContainsFunc(actionsResults, func(r [2]int) bool { return r[0] <= n && n <= r[1] })
}
