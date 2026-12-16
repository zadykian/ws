package daemon

import (
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// The tokens of the tests, made up.
const (
	testToken    = "made-up-github-token" //nolint:gosec // G101: a made-up token of the tests
	testGitToken = "made-up-git-token"    //nolint:gosec // G101: a made-up token of the tests
	guestAuth    = "Bearer made-up-guest-header"
)

func basicOf(user, password string) string {
	return "Basic " + base64.StdEncoding.EncodeToString([]byte(user+":"+password))
}

// ghProxy serves the guest ci with the test's token and servers, through u, each name resolving
// to a public address. lines takes the journal's lines. gitProxy is the same on git's socket.
func ghProxy(u *upstream, servers []Server, lines *[]string) http.Handler {
	return New(config(u, servers, lines))
}

func gitProxy(u *upstream, servers []Server, lines *[]string) http.Handler {
	return NewGit(config(u, servers, lines))
}

func config(u *upstream, servers []Server, lines *[]string) Config {
	return Config{Guest: "ci", App: testApp(time.Now), Servers: servers, Transport: u.transport("140.82.112.6"),
		Log: func(l string) { *lines = append(*lines, l) }}
}

func ok(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("answer")) }

// do sends a guest's call with its own Authorization, and gives the answer.
func do(h http.Handler, method, host, target, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, "http://"+host+target, strings.NewReader(body))
	r.Host = host
	r.Header.Set("Authorization", guestAuth)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

// The token goes to GitHub's four hosts alone, as Basic x-access-token, over TLS to the name of
// the call's Host. The guest's Authorization never reaches the upstream, and the query and the
// body pass as sent.
func TestTheTokenGoesToGitHubsHostsAlone(t *testing.T) {
	t.Parallel()
	cases := []struct{ host, auth string }{
		{"api.github.com", basicOf("x-access-token", testToken)},
		{"github.com", basicOf("x-access-token", testToken)},
		{"gist.github.com", basicOf("x-access-token", testToken)},
		{"uploads.github.com", basicOf("x-access-token", testToken)},
		{"API.GitHub.com", basicOf("x-access-token", testToken)},
		{"codeload.github.com", ""},
		{"raw.githubusercontent.com", ""},
		{"productionresultssa3.blob.core.windows.net", ""},
	}
	for _, c := range cases {
		u := newUpstream(t, ok)
		var lines []string
		w := do(ghProxy(u, nil, &lines), http.MethodPost, c.host, "/repos/o/r?page=2", "the body")
		want := call{strings.ToLower(c.host), "/repos/o/r", "page=2", c.auth, "the body"}
		if w.Code != http.StatusOK || w.Body.String() != "answer" || len(u.calls) != 1 || u.calls[0] != want {
			t.Errorf("%s: %d %q, upstream took %+v; want %+v", c.host, w.Code, w.Body.String(), u.calls, want)
		}
	}
}

// A Host off the list gets 403 and no dial: loopback, a port, an Azure tenant's store, or a name
// that only ends like GitHub's.
func TestAHostOffTheListGets403(t *testing.T) {
	t.Parallel()
	for _, host := range []string{
		"127.0.0.1", "localhost", "127.0.0.1:14381", "api.github.com:443", "evil.example",
		"productionresultssa25.blob.core.windows.net", "productionresultssa200.blob.core.windows.net",
		"productionresultssa03.blob.core.windows.net", "tenant.blob.core.windows.net", "githubusercontent.com",
		"api.github.com.evil.example", "evilgithub.com",
	} {
		u := newUpstream(t, ok)
		var lines []string
		w := do(ghProxy(u, nil, &lines), http.MethodGet, host, "/", "")
		if w.Code != http.StatusForbidden || len(u.dialed) != 0 || len(lines) != 1 {
			t.Errorf("%s: %d, dialed %v, lines %q; want 403, no dial and a line", host, w.Code, u.dialed, lines)
		}
	}
}

// A redirect goes back to the guest as sent: the git proxy follows none, so the token never reaches
// its target.
func TestARedirectGoesBackAsSent(t *testing.T) {
	t.Parallel()
	u := newUpstream(t, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "https://codeload.github.com/o/r/legacy.tar.gz/main", http.StatusFound)
	})
	var lines []string
	w := do(ghProxy(u, nil, &lines), http.MethodGet, "api.github.com", "/repos/o/r/tarball", "")
	if w.Code != http.StatusFound || w.Header().Get("Location") != "https://codeload.github.com/o/r/legacy.tar.gz/main" ||
		len(u.calls) != 1 {
		t.Errorf("got %d to %q after %d calls; want 302 to codeload's after one", w.Code, w.Header().Get("Location"), len(u.calls))
	}
}

// A resolver that answers loopback or a private address gets no dial, and the guest a 502. The App
// holds a token, so that the dial of the call itself is the one refused, not the mint's.
func TestADeniedAddressGetsNoDial(t *testing.T) {
	t.Parallel()
	for _, addr := range []string{"127.0.0.1", "10.1.2.3", "192.168.1.1", "::1", "::ffff:127.0.0.1", "fd00::1"} {
		u := newUpstream(t, ok)
		var lines []string
		app := testApp(time.Now)
		app.token, app.expires = testToken, time.Now().Add(time.Hour)
		h := New(Config{Guest: "ci", App: app, Transport: u.transport(addr), Log: func(l string) { lines = append(lines, l) }})
		w := do(h, http.MethodGet, "api.github.com", "/", "")
		if w.Code != http.StatusBadGateway || len(u.dialed) != 0 || len(lines) != 1 || !strings.Contains(lines[0], "status=502") {
			t.Errorf("%s: %d, dialed %v, lines %q; want 502 and no dial", addr, w.Code, u.dialed, lines)
		}
	}
}

// The loopback of git's leads /github.com/ and /gist.github.com/ to GitHub with the token, and
// /KEY/ to that server with its own. Another key, or a guest with no servers, gets 404 and no dial.
func TestTheLoopbackRoutesByItsPath(t *testing.T) {
	t.Parallel()
	servers, err := ParseServers([]byte("[\"https://git.example.org/group/\"]\ntoken = \"" + testGitToken + "\"\nusername = \"me\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		servers []Server
		path    string
		code    int
		want    call
	}{
		{nil, "/github.com/o/r.git/info/refs?service=git-upload-pack", 200,
			call{"github.com", "/o/r.git/info/refs", "service=git-upload-pack", basicOf("x-access-token", testToken), ""}},
		{nil, "/gist.github.com/abc.git/info/refs", 200,
			call{"gist.github.com", "/abc.git/info/refs", "", basicOf("x-access-token", testToken), ""}},
		{servers, "/git.example.org_group/repo.git/info/refs", 200,
			call{"git.example.org", "/group/repo.git/info/refs", "", basicOf("me", testGitToken), ""}},
		{nil, "/git.example.org_group/repo.git/info/refs", 404, call{}},
		{servers, "/git.example.org/repo.git/info/refs", 404, call{}},
		{servers, "/git.example.org_group/../x", 400, call{}},
	}
	for _, c := range cases {
		u := newUpstream(t, ok)
		var lines []string
		w := do(gitProxy(u, c.servers, &lines), http.MethodGet, "127.0.0.1:14380", c.path, "")
		switch {
		case w.Code != c.code:
			t.Errorf("%s: %d, want %d", c.path, w.Code, c.code)
		case c.code != 200 && len(u.dialed) != 0:
			t.Errorf("%s: dialed %v, want none", c.path, u.dialed)
		case c.code == 200 && (len(u.calls) != 1 || u.calls[0] != c.want):
			t.Errorf("%s: upstream took %+v, want %+v", c.path, u.calls, c.want)
		}
	}
}

// The journal's line names the guest, the method, the host, the path and the status, and holds no
// token, header or query.
func TestTheJournalsLineHoldsNoSecret(t *testing.T) {
	t.Parallel()
	servers, err := ParseServers([]byte("[\"https://git.example.org\"]\ntoken = \"" + testGitToken + "\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	u := newUpstream(t, ok)
	var lines []string
	h, g := ghProxy(u, servers, &lines), gitProxy(u, servers, &lines)
	do(h, http.MethodGet, "api.github.com", "/user?access_token=made-up-query", "")
	do(g, http.MethodGet, "127.0.0.1:14380", "/git.example.org/r.git?made-up-query", "")
	do(h, http.MethodGet, "evil.example", "/x?made-up-query", "")
	want := []string{
		`guest=ci method="GET" host="api.github.com" path="/user" status=200`,
		`guest=ci method="GET" host="git.example.org" path="/r.git" status=200`,
		`guest=ci method="GET" host="evil.example" path="/x" status=403`,
	}
	if strings.Join(lines, "\n") != strings.Join(want, "\n") {
		t.Errorf("lines %q, want %q", lines, want)
	}
	for _, l := range lines {
		for _, secret := range []string{testToken, testGitToken, "made-up-guest-header", "made-up-query", "Basic"} {
			if strings.Contains(l, secret) {
				t.Errorf("the line %q holds %q", l, secret)
			}
		}
	}
}

// Any process of the guest opens git's port, so its socket takes git's loopback alone. GitHub's API
// there gets 403 and no token, and the loopback's Host gets 403 on gh's socket.
func TestEachSocketTakesItsOwnHostsAlone(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		h          func(*upstream, []Server, *[]string) http.Handler
		host, name string
	}{
		{gitProxy, "api.github.com", "git's socket, GitHub's API"},
		{gitProxy, "github.com", "git's socket, GitHub"},
		{gitProxy, "127.0.0.1", "git's socket, the loopback with no port"},
		{ghProxy, "127.0.0.1:14380", "gh's socket, git's loopback"},
	} {
		u := newUpstream(t, ok)
		var lines []string
		if w := do(c.h(u, nil, &lines), http.MethodGet, c.host, "/github.com/o/r.git/info/refs", ""); w.Code != http.StatusForbidden {
			t.Errorf("%s: %d, want 403", c.name, w.Code)
		}
		if len(u.dialed) != 0 || len(u.calls) != 0 {
			t.Errorf("%s: dialed %v, took %+v, want none", c.name, u.dialed, u.calls)
		}
	}
}

// Where the mint fails, a call to GitHub gets 502 and goes nowhere, on both sockets, and the
// journal holds the cause with no secret. With no App, a call goes with no token.
func TestAFailedMintGets502AndNoAppGoesBare(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		h          func(*upstream, []Server, *[]string) http.Handler
		host, path string
	}{
		{ghProxy, "api.github.com", "/user"},
		{ghProxy, "github.com", "/user"},
		{gitProxy, "127.0.0.1:14380", "/github.com/o/r.git/info/refs"},
	} {
		u := newUpstream(t, ok)
		u.app.installations = nil
		var lines []string
		w := do(c.h(u, nil, &lines), http.MethodGet, c.host, c.path, "")
		if w.Code != http.StatusBadGateway || len(u.calls) != 0 || len(lines) != 1 || !strings.Contains(lines[0], "installations") ||
			strings.Contains(lines[0]+w.Body.String(), "eyJ") {
			t.Errorf("%s: %d, %d calls, lines %q; want 502, no call and a line with the cause", c.host, w.Code, len(u.calls), lines)
		}
	}
	u := newUpstream(t, ok)
	var lines []string
	h := New(Config{Guest: "ci", Transport: u.transport("140.82.112.6"), Log: func(l string) { lines = append(lines, l) }})
	if w := do(h, http.MethodGet, "api.github.com", "/user", ""); w.Code != http.StatusOK || len(u.calls) != 1 || u.calls[0].auth != "" {
		t.Errorf("no App: %d, calls %+v, want a call with no Authorization", w.Code, u.calls)
	}
}
