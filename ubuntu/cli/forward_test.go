package cli

import (
	"bufio"
	"bytes"
	"context"
	"io"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// forwardCreds is the forwarder's directory of credentials in these tests.
const forwardCreds = "/run/credentials/ws-forward@ci.service"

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

// runForwardServe runs ws ubuntu host forward serve ARGS on m with env, and listeners as the
// sockets that systemd passed, until ctx ends. Its standard error goes to stderr.
func runForwardServe(ctx context.Context, m *effecttest.Machine, env map[string]string, stderr io.Writer,
	listeners func() ([]net.Listener, error), args ...string) error {
	getenv := func(name string) string { return env[name] }
	c := newForwardCmd(enginecli.Env{Machine: m, Getenv: getenv}, listeners)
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

// serve answers on the passed socket with no dial: 403 for a Host off the list, and 404 for a key
// that the credentials hold no server of. The journal gets a line a call.
func TestForwardServeAnswersOnThePassedSocket(t *testing.T) {
	m := effecttest.NewMachine()
	m.Files[forwardCreds+"/ws-github-token"] = []byte("made-up-token\n")
	sock := filepath.Join(t.TempDir(), "forward.sock")
	l, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	stderr := &syncBuffer{}
	done := make(chan error, 1)
	go func() {
		done <- runForwardServe(ctx, m, map[string]string{"CREDENTIALS_DIRECTORY": forwardCreds}, stderr,
			func() ([]net.Listener, error) { return []net.Listener{l}, nil }, "ci")
	}()
	if got := ask(t, sock, "127.0.0.1", "/"); got != http.StatusForbidden {
		t.Errorf("Host 127.0.0.1: %d, want 403", got)
	}
	if got := ask(t, sock, "127.0.0.1:14380", "/git.example.org/r.git"); got != http.StatusNotFound {
		t.Errorf("a key with no server: %d, want 404", got)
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
	if lines := strings.Count(stderr.String(), "guest=ci "); lines != 2 || strings.Contains(stderr.String(), "made-up") {
		t.Errorf("stderr %q, want two lines and no token", stderr.String())
	}
}

func TestForwardServeRefusesWhatItCannotServe(t *testing.T) {
	m := effecttest.NewMachine()
	m.Files[forwardCreds+"/ws-git-tokens"] = []byte("[\"https://a.example\"]\ntoken = \"made-up t\"\n")
	none := func() ([]net.Listener, error) { return nil, nil }
	creds := map[string]string{"CREDENTIALS_DIRECTORY": forwardCreds}
	for _, tc := range []struct {
		name  string
		env   map[string]string
		guest string
		want  string
	}{
		{"a path for a guest", nil, "../ci", "is not of the form"},
		{"a bad table", creds, "ci", "ws-git-tokens: the table 1 of 1"},
		{"a bad range", map[string]string{"WS_FORWARD_ALLOW": "10.0.0.0/33"}, "ci", "which is no range"},
		{"no socket", nil, "ci", "systemd passed 0 sockets"},
	} {
		err := runForwardServe(context.Background(), m, tc.env, io.Discard, none, tc.guest)
		if err == nil || !strings.Contains(err.Error(), tc.want) || strings.Contains(err.Error(), "made-up") {
			t.Errorf("%s: serve = %v, want an error with %q and no value", tc.name, err, tc.want)
		}
	}
}
