package cli

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"errors"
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
const gitProxyCreds = "/run/credentials/ws-git-proxy@ci.service"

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

// runGitProxyServe runs ws ubuntu host gitproxy serve ARGS on m with env, and listeners as the
// sockets that systemd passed, until ctx ends. Its standard error goes to stderr.
func runGitProxyServe(ctx context.Context, m *effecttest.Machine, env map[string]string, stderr io.Writer,
	listeners func() ([]net.Listener, error), args ...string) error {
	getenv := func(name string) string { return env[name] }
	c := newGitProxyCmd(enginecli.Env{Machine: m, Getenv: getenv}, &effecttest.Units{}, listeners)
	c.SetArgs(append([]string{"serve"}, args...))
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

// startGitProxyServe runs serve GUEST on m's credentials and two sockets, gh's and git's. stop ends
// it, and gives what it logged once it has ended.
func startGitProxyServe(t *testing.T, m *effecttest.Machine, guest string) (sock, gitSock string, stop func() string) {
	t.Helper()
	dir := t.TempDir()
	sock, gitSock = filepath.Join(dir, "git-proxy-gh.sock"), filepath.Join(dir, "git-proxy-git.sock")
	var ls []net.Listener
	for _, s := range []string{sock, gitSock} {
		l, err := net.Listen("unix", s)
		if err != nil {
			t.Fatal(err)
		}
		ls = append(ls, l)
	}
	ctx, cancel := context.WithCancel(context.Background())
	stderr := &syncBuffer{}
	done := make(chan error, 1)
	go func() {
		done <- runGitProxyServe(ctx, m, map[string]string{"CREDENTIALS_DIRECTORY": gitProxyCreds}, stderr,
			func() ([]net.Listener, error) { return ls, nil }, guest)
	}()
	return sock, gitSock, func() string {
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

// serve answers on the two passed sockets with no dial. A Host off the list gets 403, as does
// GitHub's API on git's socket. A key with no server gets 404. The journal gets a line a call.
func TestGitProxyServeAnswersOnThePassedSocket(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Files[gitProxyCreds+"/ws-github-app-private-key"] = appKeyPEM(t)
	sock, gitSock, stop := startGitProxyServe(t, m, "ci")
	if got := ask(t, sock, "127.0.0.1", "/"); got != http.StatusForbidden {
		t.Errorf("Host 127.0.0.1: %d, want 403", got)
	}
	if got := ask(t, gitSock, "127.0.0.1:14380", "/git.example.org/r.git"); got != http.StatusNotFound {
		t.Errorf("a key with no server: %d, want 404", got)
	}
	if got := ask(t, gitSock, "api.github.com", "/user"); got != http.StatusForbidden {
		t.Errorf("GitHub's API on git's socket: %d, want 403", got)
	}
	if said := stop(); strings.Count(said, "guest=ci ") != 3 {
		t.Errorf("stderr %q, want three lines", said)
	}
}

// A key and a list that do not parse fail their own calls alone: GitHub's get 502, and git's other
// servers 404. The journal names each credential and its fault, and holds no value.
func TestGitProxyServeOutlivesABadCredential(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Files[gitProxyCreds+"/ws-github-app-private-key"] = []byte("made-up-token\n")
	m.Files[gitProxyCreds+"/ws-git-tokens"] = []byte("[\"https://git.example.org\"]\ntoken = \"made-up t\"\n")
	sock, gitSock, stop := startGitProxyServe(t, m, "ci")
	if got := ask(t, sock, "api.github.com", "/user"); got != http.StatusBadGateway {
		t.Errorf("GitHub's API by a bad key: %d, want 502", got)
	}
	if got := ask(t, gitSock, "127.0.0.1:14380", "/git.example.org/r.git"); got != http.StatusNotFound {
		t.Errorf("a server of a bad list: %d, want 404", got)
	}
	said := stop()
	for _, want := range []string{"the credential ws-github-app-private-key: the App's key", "the credential ws-git-tokens: the table 1 of 1"} {
		if !strings.Contains(said, want) {
			t.Errorf("stderr %q, want %q in it", said, want)
		}
	}
	if strings.Contains(said, "made-up") {
		t.Errorf("stderr %q holds a credential's text", said)
	}
}

// The server closes a keep-alive connection once it idles, so that a guest holds no number of them
// open, each with its goroutine and file.
func TestGitProxyRunClosesAnIdleConnection(t *testing.T) {
	t.Parallel()
	l, err := net.Listen("unix", filepath.Join(t.TempDir(), "git-proxy-gh.sock"))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	h := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("ok")) })
	go func() { done <- gitProxyRun(ctx, []served{{l, h}}, 100*time.Millisecond) }()
	defer func() {
		cancel()
		if err := <-done; err != nil {
			t.Errorf("run = %v, want nil once it stops", err)
		}
	}()
	c, err := net.Dial("unix", l.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	r := bufio.NewReader(c)
	if _, err := io.WriteString(c, "GET / HTTP/1.1\r\nHost: api.github.com\r\n\r\n"); err != nil {
		t.Fatal(err)
	}
	res, err := http.ReadResponse(r, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = io.Copy(io.Discard, res.Body)
	_ = res.Body.Close()
	_ = c.SetReadDeadline(time.Now().Add(5 * time.Second))
	if _, err := r.ReadByte(); !errors.Is(err, io.EOF) {
		t.Errorf("an idle connection's read = %v, want EOF as the server closes it", err)
	}
}

func TestGitProxyServeRefusesWhatItCannotServe(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	none := func() ([]net.Listener, error) { return nil, nil }
	for _, tc := range []struct {
		name  string
		env   map[string]string
		guest string
		want  string
	}{
		{"a path for a guest", nil, "../ci", "is not of the form"},
		{"a name longer than a guest's", nil, "thirteen-long", "is not of the form of a guest's name: 1 to 12 lowercase letters"},
		{"a bad range", map[string]string{"WS_GIT_PROXY_ALLOW": "10.0.0.0/33"}, "ci", "which is no range"},
		{"no socket", nil, "ci", "systemd passed 0 sockets, want two"},
	} {
		err := runGitProxyServe(context.Background(), m, tc.env, io.Discard, none, tc.guest)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: serve = %v, want an error with %q", tc.name, err, tc.want)
		}
	}
}

// The service's IPAddressDeny= lists the ranges that the git proxy's own dialer refuses, localhost
// as 127.0.0.0/8 and ::1.
func TestTheGitProxyDenyIsTheDialersOwn(t *testing.T) {
	t.Parallel()
	text, err := os.ReadFile(rolesDir + "/gitproxy/files/ws-git-proxy@.service")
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
