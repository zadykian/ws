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

// runGitProxyServe runs ws ubuntu host git-proxy serve ARGS on m with env, and listeners as the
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

// serve answers on the two passed sockets with no dial. A Host off the list gets 403, as does
// GitHub's API on git's socket. A key with no server gets 404. The journal gets a line a call.
func TestGitProxyServeAnswersOnThePassedSocket(t *testing.T) {
	m := effecttest.NewMachine()
	m.Files[gitProxyCreds+"/ws-github-app-private-key"] = appKeyPEM(t)
	dir := t.TempDir()
	sock, gitSock := filepath.Join(dir, "git-proxy-gh.sock"), filepath.Join(dir, "git-proxy-git.sock")
	l, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	gitL, err := net.Listen("unix", gitSock)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	stderr := &syncBuffer{}
	done := make(chan error, 1)
	go func() {
		done <- runGitProxyServe(ctx, m, map[string]string{"CREDENTIALS_DIRECTORY": gitProxyCreds}, stderr,
			func() ([]net.Listener, error) { return []net.Listener{l, gitL}, nil }, "ci")
	}()
	if got := ask(t, sock, "127.0.0.1", "/"); got != http.StatusForbidden {
		t.Errorf("Host 127.0.0.1: %d, want 403", got)
	}
	if got := ask(t, gitSock, "127.0.0.1:14380", "/git.example.org/r.git"); got != http.StatusNotFound {
		t.Errorf("a key with no server: %d, want 404", got)
	}
	if got := ask(t, gitSock, "api.github.com", "/user"); got != http.StatusForbidden {
		t.Errorf("GitHub's API on git's socket: %d, want 403", got)
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("serve = %v, want nil once it stops", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("serve did not stop with its context")
	}
	if lines := strings.Count(stderr.String(), "guest=ci "); lines != 3 || strings.Contains(stderr.String(), "made-up") {
		t.Errorf("stderr %q, want three lines and no token", stderr.String())
	}
}

// The server closes a keep-alive connection once it idles, so that a guest holds no number of them
// open, each with its goroutine and file.
func TestGitProxyRunClosesAnIdleConnection(t *testing.T) {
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
	m := effecttest.NewMachine()
	m.Files[gitProxyCreds+"/ws-git-tokens"] = []byte("[\"https://a.example\"]\ntoken = \"made-up t\"\n")
	none := func() ([]net.Listener, error) { return nil, nil }
	creds := map[string]string{"CREDENTIALS_DIRECTORY": gitProxyCreds}
	for _, tc := range []struct {
		name  string
		env   map[string]string
		guest string
		want  string
	}{
		{"a path for a guest", nil, "../ci", "is not of the form"},
		{"a bad table", creds, "ci", "ws-git-tokens: the table 1 of 1"},
		{"a bad range", map[string]string{"WS_GIT_PROXY_ALLOW": "10.0.0.0/33"}, "ci", "which is no range"},
		{"no socket", nil, "ci", "systemd passed 0 sockets, want two"},
	} {
		err := runGitProxyServe(context.Background(), m, tc.env, io.Discard, none, tc.guest)
		if err == nil || !strings.Contains(err.Error(), tc.want) || strings.Contains(err.Error(), "made-up") {
			t.Errorf("%s: serve = %v, want an error with %q and no value", tc.name, err, tc.want)
		}
	}
}

// A credential that holds no App's key stops the git proxy, whose error names the credential and
// holds none of its text.
func TestGitProxyServeRefusesAKeyThatIsNone(t *testing.T) {
	m := effecttest.NewMachine()
	m.Files[gitProxyCreds+"/ws-github-app-private-key"] = []byte("made-up-token\n")
	creds := map[string]string{"CREDENTIALS_DIRECTORY": gitProxyCreds}
	err := runGitProxyServe(context.Background(), m, creds, io.Discard, func() ([]net.Listener, error) { return nil, nil }, "ci")
	if err == nil || !strings.Contains(err.Error(), "ws-github-app-private-key: the App's key") || strings.Contains(err.Error(), "made-up") {
		t.Errorf("serve = %v, want an error that names the credential and holds no value", err)
	}
}

// The service's IPAddressDeny= lists the ranges that the git proxy's own dialer refuses, localhost
// as 127.0.0.0/8 and ::1.
func TestTheGitProxyDenyIsTheDialersOwn(t *testing.T) {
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

// The git proxies stand, with their credentials and servers, before the guests' setups, which clone
// through them, and after the agents' keys, whose `/run/ws/guests` they need.
func TestTheGitProxiesComeBeforeTheGuests(t *testing.T) {
	before(t, "state/ssh-agent-keys", "credential/ws-git-tokens", "file/git-proxy-socket")
	before(t, "credential/ws-git-tokens", "file/git-proxy-socket", "file/git-proxy-service", "state/git-proxy-guests")
	before(t, "state/git-proxy-guests", "state/git-proxy-credentials", "state/git-proxy-servers", "state/incus-guests")
}

// servers writes git-servers.toml in the secrets task's run alone, with no token.
func TestGitProxyServersWritesInTheTasksRunAlone(t *testing.T) {
	tokens := "[\"https://git.example.org\"]\ntoken = \"made-up\"\n" //nolint:gosec // G101: a made-up value of a test
	for _, task := range []string{"", "secrets"} {
		m := effecttest.NewMachine()
		env := map[string]string{"MISE_TASK_NAME": task, "WS_GIT_TOKENS": tokens}
		p := enginecli.Env{Machine: m, Getenv: func(n string) string { return env[n] },
			LookupEnv: func(n string) (string, bool) { v, ok := env[n]; return v, ok }}
		c := newGitProxyCmd(p, &effecttest.Units{}, nil)
		c.SetArgs([]string{"servers"})
		c.SetOut(io.Discard)
		c.SetErr(io.Discard)
		if err := c.Execute(); err != nil {
			t.Fatal(err)
		}
		text, written := m.Files["/etc/ws/git-proxy/git-servers.toml"]
		if written != (task == "secrets") || strings.Contains(string(text), "made-up") {
			t.Errorf("task %q: git-servers.toml %q, written %v", task, text, written)
		}
	}
}

func TestGitProxyGuestsStartsTheValuesGuestsSockets(t *testing.T) {
	m := effecttest.NewMachine()
	m.Files[hostVars] = []byte(guestsFile)
	u := &effecttest.Units{}
	run := func(args ...string) error {
		c := newGitProxyCmd(enginecli.Env{Machine: m}, u, nil)
		c.SetArgs(append([]string{"guests"}, args...))
		c.SetOut(io.Discard)
		c.SetErr(io.Discard)
		return c.Execute()
	}
	if err := run("--check"); !errors.Is(err, enginecli.ErrDue) || !strings.Contains(err.Error(), "ws-git-proxy@lab.socket") {
		t.Fatalf("guests --check = %v, want lab's socket due", err)
	}
	if err := run(); err != nil {
		t.Fatal(err)
	}
	if err := run("--check"); err != nil {
		t.Errorf("guests --check after a run = %v, want nothing due", err)
	}
}
