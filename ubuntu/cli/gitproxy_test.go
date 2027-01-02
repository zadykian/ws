package cli

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"io"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	gitproxydaemon "github.com/zadykian/ws/ubuntu/roles/gitproxy/daemon"
)

// gitProxyCreds is the git proxy's directory of credentials in these tests.
const gitProxyCreds = "/run/credentials/ws-git-proxy.service"

// syncBuffer is stderr that the server's goroutine writes and the test reads.
type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

// passed is a listener whose path is at, as systemd binds it. A test binds no path of /run.
type passed struct {
	net.Listener
	at string
}

func (p passed) Addr() net.Addr { return &net.UnixAddr{Name: p.at, Net: "unix"} }

// runGitProxyServe runs ws ubuntu host gitproxy serve on m with env, and ls as the sockets that
// systemd passed, until ctx ends. Its standard error goes to stderr.
func runGitProxyServe(ctx context.Context, m *effecttest.Machine, env map[string]string, stderr io.Writer, ls ...net.Listener) error {
	getenv := func(name string) string { return env[name] }
	c := newGitProxyCmd(enginecli.Env{Machine: m, Getenv: getenv}, func() ([]net.Listener, error) { return ls, nil })
	c.SetArgs([]string{"serve"})
	c.SetOut(io.Discard)
	c.SetErr(stderr)
	return c.ExecuteContext(ctx)
}

// ask sends one call over the unix socket at sock, with Host host, and gives its status.
func ask(t *testing.T, sock, host, path string) int {
	conn, err := net.Dial("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	req, err := http.NewRequest(http.MethodGet, "http://"+host+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Host = host
	if err := req.Write(conn); err != nil {
		t.Fatal(err)
	}
	resp, err := http.ReadResponse(bufio.NewReader(conn), req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	return resp.StatusCode
}

// appKeyPEM is an App's key as GitHub issues it, made for the test.
func appKeyPEM(t *testing.T) []byte {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)})
}

// gitProxySocks are the sockets of ci and of lab, in the order that the tests pass them.
var gitProxySocks = []string{"ci/git-proxy-gh.sock", "ci/git-proxy-git.sock", "lab/git-proxy-gh.sock", "lab/git-proxy-git.sock"}

// startGitProxyServe runs serve on m's credentials with lab the reviewer and the sockets of
// gitProxySocks, each below dir. stop ends it, and gives what it logged once it has ended.
func startGitProxyServe(t *testing.T, m *effecttest.Machine) (dir string, stop func() string) {
	t.Helper()
	dir = t.TempDir()
	var ls []net.Listener
	for _, s := range gitProxySocks {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, s)), 0o700); err != nil {
			t.Fatal(err)
		}
		l, err := net.Listen("unix", filepath.Join(dir, s))
		if err != nil {
			t.Fatal(err)
		}
		ls = append(ls, passed{l, "/run/ws/guests/" + s})
	}
	ctx, cancel := context.WithCancel(context.Background())
	stderr := &syncBuffer{}
	done := make(chan error, 1)
	env := map[string]string{"CREDENTIALS_DIRECTORY": gitProxyCreds, "WS_GIT_PROXY_REVIEWER": "lab"}
	go func() { done <- runGitProxyServe(ctx, m, env, stderr, ls...) }()
	return dir, func() string {
		cancel()
		select {
		case err := <-done:
			if err != nil {
				t.Errorf("serve = %v, want nil once it stops", err)
			}
		case <-time.After(10 * time.Second):
			t.Fatal("serve did not stop with its context")
		}
		return stderr.String()
	}
}

// One server answers on every guest's two sockets with no dial, and the journal names the guest of
// the socket, whatever the call says. A Host off the list gets 403, as does GitHub's API on git's
// socket. A key with no server gets 404.
func TestGitProxyServeKnowsTheCallerByItsSocket(t *testing.T) {
	t.Parallel()
	dir, stop := startGitProxyServe(t, effecttest.NewMachine())
	for _, guest := range []string{"ci", "lab"} {
		sock, gitSock := filepath.Join(dir, guest, "git-proxy-gh.sock"), filepath.Join(dir, guest, "git-proxy-git.sock")
		if got := ask(t, sock, "127.0.0.1", "/run/ws/guests/other"); got != http.StatusForbidden {
			t.Errorf("%s: Host 127.0.0.1: %d, want 403", guest, got)
		}
		if got := ask(t, gitSock, "127.0.0.1:14380", "/git.example.org/r.git?guest=other"); got != http.StatusNotFound {
			t.Errorf("%s: a key with no server: %d, want 404", guest, got)
		}
		if got := ask(t, gitSock, "api.github.com", "/user"); got != http.StatusForbidden {
			t.Errorf("%s: GitHub's API on git's socket: %d, want 403", guest, got)
		}
	}
	said := stop()
	if strings.Count(said, "guest=ci ") != 3 || strings.Count(said, "guest=lab ") != 3 || strings.Contains(said, "guest=other") {
		t.Errorf("stderr %q, want three lines of ci and three of lab", said)
	}
}

// A key and a list that do not parse fail their own calls alone: GitHub's get 502, and git's other
// servers 404. The journal names each credential and its fault, and holds no value.
func TestGitProxyServeOutlivesABadCredential(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Files[gitProxyCreds+"/ws-github-app-private-key"] = []byte("made-up-token\n")
	m.Files[gitProxyCreds+"/ws-github-review-app-private-key"] = []byte("made-up-review\n")
	m.Files[gitProxyCreds+"/ws-git-tokens"] = []byte("[\"https://git.example.org\"]\ntoken = \"made-up t\"\n")
	dir, stop := startGitProxyServe(t, m)
	for _, guest := range []string{"ci", "lab"} {
		if got := ask(t, filepath.Join(dir, guest, "git-proxy-gh.sock"), "api.github.com", "/user"); got != http.StatusBadGateway {
			t.Errorf("%s: GitHub's API by a bad key: %d, want 502", guest, got)
		}
		if got := ask(t, filepath.Join(dir, guest, "git-proxy-git.sock"), "127.0.0.1:14380", "/git.example.org/r.git"); got != http.StatusNotFound {
			t.Errorf("%s: a server of a bad list: %d, want 404", guest, got)
		}
	}
	said := stop()
	for _, want := range []string{"the credential ws-github-app-private-key: the App's key", "the credential ws-git-tokens: the table 1 of 1",
		"the credential ws-github-review-app-private-key: the App's key"} {
		if !strings.Contains(said, want) {
			t.Errorf("stderr %q, want %q in it", said, want)
		}
	}
	if strings.Contains(said, "made-up") {
		t.Errorf("stderr %q holds a credential's text", said)
	}
}

// The path is the one proof of the caller, so serve starts on no socket whose path names none.
func TestGitProxyServeRefusesWhatItCannotServe(t *testing.T) {
	t.Parallel()
	good := passed{at: "/run/ws/guests/ci/git-proxy-gh.sock"}
	for _, tc := range []struct {
		name string
		env  map[string]string
		ls   []net.Listener
		want string
	}{
		{"a reviewer of no guest's form", map[string]string{"WS_GIT_PROXY_REVIEWER": "../ci"}, []net.Listener{good}, "1 to 12 lowercase letters"},
		{"a bad range", map[string]string{"WS_GIT_PROXY_ALLOW": "10.0.0.0/33"}, []net.Listener{good}, "which is no range"},
		{"no socket", nil, nil, "systemd passed no socket"},
		{"a file that is none", nil, []net.Listener{good, nil}, "no listening socket"},
		{"another directory", nil, []net.Listener{passed{at: "/run/ws/ci/git-proxy-gh.sock"}}, "is not /run/ws/guests/GUEST/"},
		{"a name of no guest's form", nil, []net.Listener{good, passed{at: "/run/ws/guests/thirteen-long/git-proxy-gh.sock"}}, "is not /run/ws/guests/GUEST/"},
		{"a directory below a guest's", nil, []net.Listener{passed{at: "/run/ws/guests/ci/lab/git-proxy-gh.sock"}}, "is not /run/ws/guests/GUEST/"},
		{"another socket of a guest's", nil, []net.Listener{passed{at: "/run/ws/guests/ci/ssh-agent.sock"}}, "is not /run/ws/guests/GUEST/"},
		{"no path", nil, []net.Listener{passed{}}, "is not /run/ws/guests/GUEST/"},
	} {
		err := runGitProxyServe(t.Context(), effecttest.NewMachine(), tc.env, io.Discard, tc.ls...)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: serve = %v, want an error with %q", tc.name, err, tc.want)
		}
	}
}

// The service's IPAddressDeny= lists the ranges that the git proxy's own dialer refuses, localhost
// as 127.0.0.0/8 and ::1.
func TestTheGitProxyDenyIsTheDialersOwn(t *testing.T) {
	t.Parallel()
	text, err := os.ReadFile(rolesDir + "/gitproxy/files/ws-git-proxy.service.tmpl")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for line := range strings.Lines(string(text)) {
		rest, ok := strings.CutPrefix(strings.TrimSpace(line), "IPAddressDeny=")
		if !ok {
			continue
		}
		for _, f := range strings.Fields(rest) {
			if f == "localhost" {
				got = append(got, "127.0.0.0/8", "::1/128")
				continue
			}
			got = append(got, netip.MustParsePrefix(f).String())
		}
	}
	var want []string
	for _, p := range gitproxydaemon.Denied {
		want = append(want, p.String())
	}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("IPAddressDeny= %q, want %q", got, want)
	}
}
