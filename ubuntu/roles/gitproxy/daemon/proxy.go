package daemon

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"net/http/httputil"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/zadykian/ws/ubuntu/handles"
)

// Config is what one guest's git proxy serves.
type Config struct {
	// Guest names the guest in the journal's lines.
	Guest string
	// App mints GitHub's token, which TokenHosts get. Nil, a call goes with no token.
	App *App
	// Servers are git's other servers, which this guest alone reaches.
	Servers []Server
	// Transport calls the upstream: Transport's, in a real run.
	Transport http.RoundTripper
	// Log takes the journal's line of each call.
	Log func(line string)
}

// handler routes each call of one guest's.
type handler struct {
	c       Config
	servers map[string]Server
	// git makes this the git socket's: git's loopback alone, and every other Host 403.
	git bool
}

// New returns the git proxy of c for gh's socket. It routes a call by its Host, adds its token, and
// passes it and its answer as sent, a redirect too. It reads no body, and refuses git's loopback.
func New(c Config) http.Handler { return newHandler(c, false) }

// NewGit returns the git proxy of c for the socket that git's port leads to, which any process of
// the guest opens. It routes git's loopback alone, so GitHub's API gets no token there.
func NewGit(c Config) http.Handler { return newHandler(c, true) }

func newHandler(c Config, git bool) handler {
	h := handler{c: c, servers: map[string]Server{}, git: git}
	for _, s := range c.Servers {
		h.servers[s.Key] = s
	}
	return h
}

// Transport is the git proxy's client: TLS by roots, the system's where nil, through d, and never
// a proxy of the environment's.
func Transport(d Dialer, roots *x509.CertPool) *http.Transport {
	return &http.Transport{
		Proxy:               nil,
		DialContext:         d.DialContext,
		TLSClientConfig:     &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12},
		ForceAttemptHTTP2:   true,
		TLSHandshakeTimeout: 10 * time.Second,
		IdleConnTimeout:     90 * time.Second,
	}
}

// target is where a call goes, with the Authorization it takes, if any. err is the cause of a
// refusal, for the journal alone.
type target struct {
	url  *url.URL
	auth string
	err  error
}

func (h handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	rec := &recorder{ResponseWriter: w}
	t, status, why := h.route(r)
	if status != 0 {
		http.Error(rec, why, status)
		h.log(r.Method, r.Host, r.URL.Path, rec.status, t.err)
		return
	}
	var failed error
	p := &httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.Out.URL = t.url
			pr.Out.Host = ""
			pr.Out.Header.Del("Authorization")
			if t.auth != "" {
				pr.Out.Header.Set("Authorization", t.auth)
			}
		},
		Transport:     h.c.Transport,
		FlushInterval: -1,
		ErrorHandler: func(w http.ResponseWriter, _ *http.Request, err error) {
			failed = err
			w.WriteHeader(http.StatusBadGateway)
		},
	}
	p.ServeHTTP(rec, r)
	h.log(r.Method, t.url.Host, t.url.Path, rec.status, failed)
}

// route gives the call's target, or the status and reason of a refusal.
func (h handler) route(r *http.Request) (target, int, string) {
	host := strings.ToLower(r.Host)
	if slices.Contains(strings.Split(r.URL.Path, "/"), "..") {
		return target{}, http.StatusBadRequest, "a path with .. goes nowhere"
	}
	if h.git != (host == handles.GitProxyGit.Port) {
		return target{}, http.StatusForbidden, "git's loopback and GitHub's hosts go by sockets of their own"
	}
	if h.git {
		return h.loopback(r)
	}
	auth := ""
	switch {
	case takesToken(host):
		var err error
		if auth, err = h.githubAuth(r.Context()); err != nil {
			return target{err: err}, http.StatusBadGateway, mintRefusal
		}
	case !open(host):
		return target{}, http.StatusForbidden, "the git proxy passes a call to GitHub's hosts alone"
	}
	return target{url: &url.URL{Scheme: "https", Host: host, Path: r.URL.Path, RawPath: r.URL.RawPath, RawQuery: r.URL.RawQuery}, auth: auth}, 0, ""
}

// loopback routes a call to the loopback of git's: /github.com/ and /gist.github.com/ to GitHub, and
// /KEY/ to the server of that key.
func (h handler) loopback(r *http.Request) (target, int, string) {
	first, rest, _ := strings.Cut(strings.TrimPrefix(r.URL.EscapedPath(), "/"), "/")
	rest = "/" + rest
	if slices.Contains(githubPaths, first) {
		u, err := url.Parse("https://" + first + rest)
		if err != nil {
			return target{}, http.StatusBadRequest, "the path is no URL's"
		}
		u.RawQuery = r.URL.RawQuery
		auth, err := h.githubAuth(r.Context())
		if err != nil {
			return target{err: err}, http.StatusBadGateway, mintRefusal
		}
		return target{url: u, auth: auth}, 0, ""
	}
	s, ok := h.servers[first]
	if !ok {
		return target{}, http.StatusNotFound, "no server of this guest's has the key " + first
	}
	u, err := url.Parse(s.URL.String() + rest)
	if err != nil {
		return target{}, http.StatusBadRequest, "the path is no URL's"
	}
	u.RawQuery = r.URL.RawQuery
	return target{url: u, auth: basic(s.Username, s.Token)}, 0, ""
}

// mintRefusal is what a guest reads of a token that GitHub did not mint: the journal holds the cause.
const mintRefusal = "the git proxy has no token of GitHub's"

// githubAuth is the App's installation token as Basic auth, or none without an App.
func (h handler) githubAuth(ctx context.Context) (string, error) {
	if h.c.App == nil {
		return "", nil
	}
	token, err := h.c.App.Token(ctx, h.c.Transport)
	if err != nil {
		return "", err
	}
	return basic("x-access-token", token), nil
}

func basic(user, password string) string {
	return "Basic " + base64.StdEncoding.EncodeToString([]byte(user+":"+password))
}

// log writes a call's line: no header, no body, no query, and an error's cause alone, as a URL's
// error holds the query.
func (h handler) log(method, host, path string, status int, err error) {
	line := fmt.Sprintf("guest=%s method=%q host=%q path=%q status=%d", h.c.Guest, method, host, path, status)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		line += fmt.Sprintf(" error=%q", err.Error())
	}
	h.c.Log(line)
}

// recorder keeps the status of the answer, for the journal's line.
type recorder struct {
	http.ResponseWriter
	status int
}

func (r *recorder) WriteHeader(status int) {
	if r.status == 0 && status >= 200 {
		r.status = status
	}
	r.ResponseWriter.WriteHeader(status)
}

func (r *recorder) Write(b []byte) (int, error) {
	if r.status == 0 {
		r.status = http.StatusOK
	}
	return r.ResponseWriter.Write(b)
}

// Unwrap gives the writer below, whose Flush streams the answer.
func (r *recorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }
