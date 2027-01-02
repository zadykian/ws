package cli

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/pem"
	"errors"
	"io"
	"net"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// agentCreds is the service's directory of credentials in these tests.
const agentCreds = "/run/credentials/ws-ssh-agent.service"

// runAgentServe runs ws ubuntu host sshagent serve on m, with $CREDENTIALS_DIRECTORY at dir and ls as
// the sockets that systemd passed, until ctx ends. Its standard error goes to stderr.
func runAgentServe(ctx context.Context, m *effecttest.Machine, dir string, stderr io.Writer, ls ...net.Listener) error {
	getenv := func(name string) string { return map[string]string{"CREDENTIALS_DIRECTORY": dir}[name] }
	c := newSSHAgentCmd(enginecli.Env{Machine: m, Getenv: getenv}, func() ([]net.Listener, error) { return ls, nil })
	c.SetArgs([]string{"serve"})
	c.SetOut(io.Discard)
	c.SetErr(stderr)
	return c.ExecuteContext(ctx)
}

// loadedKey puts a made-up P-256 key in the guest's credential, and returns its public half.
func loadedKey(t *testing.T, m *effecttest.Machine, guest string) ssh.PublicKey {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	block, err := ssh.MarshalPrivateKey(key, "")
	if err != nil {
		t.Fatal(err)
	}
	m.Files[agentCreds+"/sign-"+guest] = pem.EncodeToMemory(block)
	pub, err := ssh.NewPublicKey(&key.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	return pub
}

// agentOfTwo is the service of ci and lab, with each guest's key and socket.
type agentOfTwo struct {
	keys map[string]ssh.PublicKey
	// sockets listen at real paths of the test's own, and name /run's to the service.
	sockets map[string]net.Listener
	stderr  syncBuffer
	// ended gives serve's error, once.
	ended chan error
	stop  context.CancelFunc
}

// serveTwo runs the service until the test ends.
func serveTwo(t *testing.T) *agentOfTwo {
	t.Helper()
	m, dir := effecttest.NewMachine(), t.TempDir()
	ctx, stop := context.WithCancel(t.Context())
	s := &agentOfTwo{keys: map[string]ssh.PublicKey{}, sockets: map[string]net.Listener{}, ended: make(chan error, 1), stop: stop}
	t.Cleanup(stop)
	var ls []net.Listener
	for _, guest := range []string{"ci", "lab"} {
		l, err := net.Listen("unix", filepath.Join(dir, guest))
		if err != nil {
			t.Fatal(err)
		}
		s.keys[guest], s.sockets[guest] = loadedKey(t, m, guest), l
		ls = append(ls, passed{Listener: l, at: "/run/ws/guests/" + guest + "/ssh-agent.sock"})
	}
	go func() { s.ended <- runAgentServe(ctx, m, agentCreds, &s.stderr, ls...) }()
	return s
}

// end gives serve's error, which must come soon.
func (s *agentOfTwo) end(t *testing.T) error {
	t.Helper()
	select {
	case err := <-s.ended:
		return err
	case <-time.After(10 * time.Second):
		t.Fatal("serve did not end")
		return nil
	}
}

// dial connects to the guest's socket until the test ends. Its reads end after wait.
func (s *agentOfTwo) dial(t *testing.T, guest string, wait time.Duration) agent.ExtendedAgent {
	t.Helper()
	conn, err := net.Dial("unix", s.sockets[guest].Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	if err := conn.SetDeadline(time.Now().Add(wait)); err != nil {
		t.Fatal(err)
	}
	return agent.NewClient(conn)
}

// Each socket lists and signs by its own guest's key alone, and the journal names the guest whose
// request the agent refused.
func TestSSHAgentServesEachGuestItsOwnKey(t *testing.T) {
	t.Parallel()
	s := serveTwo(t)
	data := []byte("a commit")
	for guest, other := range map[string]string{"ci": "lab", "lab": "ci"} {
		client, pub := s.dial(t, guest, 10*time.Second), s.keys[guest]
		keys, err := client.List()
		if err != nil || len(keys) != 1 || keys[0].Comment != guest || string(keys[0].Blob) != string(pub.Marshal()) {
			t.Errorf("%s: List = %v, %v; want its own key alone", guest, keys, err)
		}
		if sig, err := client.Sign(pub, data); err != nil || pub.Verify(data, sig) != nil {
			t.Errorf("%s: Sign = %v, want a signature by its key", guest, err)
		}
		if _, err := client.Sign(s.keys[other], data); err == nil {
			t.Errorf("%s signs by %s's key, want it refused", guest, other)
		}
		// An answer on the same connection comes after the refusal's line.
		if _, err := client.List(); err != nil {
			t.Errorf("%s: List after the refusal = %v, want the key", guest, err)
		}
	}
	s.stop()
	if err := s.end(t); err != nil {
		t.Errorf("serve = %v, want nil once it stops", err)
	}
	lines := strings.Split(strings.TrimSpace(s.stderr.String()), "\n")
	slices.Sort(lines)
	if want := []string{"guest=ci refused a request of type 13", "guest=lab refused a request of type 13"}; !slices.Equal(lines, want) {
		t.Errorf("the journal took %q, want %q", lines, want)
	}
}

// ssh asks for an extension at each login, so a line for each would use up the journal's limit.
func TestSSHAgentLogsARefusedLockAndNoExtension(t *testing.T) {
	t.Parallel()
	s := serveTwo(t)
	client := s.dial(t, "ci", 10*time.Second)
	if _, err := client.Extension("session-bind@openssh.com", nil); !errors.Is(err, agent.ErrExtensionUnsupported) {
		t.Errorf("Extension = %v, want it unsupported", err)
	}
	if err := client.Lock([]byte("x")); err == nil {
		t.Error("Lock passed, want it refused")
	}
	if _, err := client.List(); err != nil {
		t.Errorf("List after the refusal = %v, want the key", err)
	}
	if got := s.stderr.String(); got != "guest=ci refused a request of type 22\n" {
		t.Errorf("the journal took %q, want the refused lock's line alone", got)
	}
}

// ci's root holds all the connections that its socket serves at once, and lab's agent still answers.
func TestSSHAgentServesAGuestBesideAFullOne(t *testing.T) {
	t.Parallel()
	s := serveTwo(t)
	for i := range 64 {
		if _, err := s.dial(t, "ci", 10*time.Second).List(); err != nil {
			t.Fatalf("ci's connection %d: %v, want the list", i+1, err)
		}
	}
	if _, err := s.dial(t, "ci", 200*time.Millisecond).List(); err == nil {
		t.Error("ci's connection 65 got the list, want it to wait")
	}
	if keys, err := s.dial(t, "lab", 10*time.Second).List(); err != nil || len(keys) != 1 {
		t.Errorf("lab's List beside a full ci = %v, %v; want its key", keys, err)
	}
}

// A socket that closes under the service ends it whole, so that systemd starts it on them all again.
func TestSSHAgentEndsWhereOneSocketFails(t *testing.T) {
	t.Parallel()
	s := serveTwo(t)
	if _, err := s.dial(t, "lab", 10*time.Second).List(); err != nil {
		t.Fatal(err)
	}
	_ = s.sockets["ci"].Close()
	if err := s.end(t); err == nil || !strings.Contains(err.Error(), "guest=ci: accept: ") {
		t.Errorf("serve = %v, want ci's accept to fail it", err)
	}
	if conn, err := net.Dial("unix", s.sockets["lab"].Addr().String()); err == nil {
		_ = conn.Close()
		t.Error("lab's socket listens on after the service ended")
	}
}

func TestSSHAgentServeRefusesWhatSystemdDidNotGive(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	loadedKey(t, m, "ci")
	m.Files[agentCreds+"/sign-bad"] = []byte("no key")
	good := passed{at: "/run/ws/guests/ci/ssh-agent.sock"}
	for _, tc := range []struct {
		name, dir string
		ls        []net.Listener
		want      string
	}{
		{"no directory", "", []net.Listener{good}, "no CREDENTIALS_DIRECTORY"},
		{"no socket", agentCreds, nil, "systemd passed no socket"},
		{"another socket of a guest's", agentCreds, []net.Listener{good, passed{at: "/run/ws/guests/ci/git-proxy-gh.sock"}}, "is not /run/ws/guests/GUEST/ssh-agent.sock"},
		{"a guest with no credential", agentCreds, []net.Listener{good, passed{at: "/run/ws/guests/lab/ssh-agent.sock"}}, "sign-lab"},
		{"a credential that is no key", agentCreds, []net.Listener{passed{at: "/run/ws/guests/bad/ssh-agent.sock"}}, "the credential sign-bad: parse the key"},
	} {
		err := runAgentServe(t.Context(), m, tc.dir, io.Discard, tc.ls...)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: serve = %v, want an error with %q", tc.name, err, tc.want)
		}
	}
}

func TestSSHAgentKeysChecksThenMakesTheValuesGuestsKeys(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Files[hostVars] = []byte(guestsFile)
	m.Dirs["/var/lib/ws"] = 0o755
	for _, name := range []string{"sign-lab", "deploy"} {
		m.Results["systemd-creds encrypt --with-key=host --name="+name+" - -"] = effecttest.Result{Out: []byte("c2VhbGVk\n")}
	}
	run := func(args ...string) error {
		c := newSSHAgentCmd(enginecli.Env{Machine: m}, nil)
		c.SetArgs(append([]string{"keys"}, args...))
		c.SetOut(io.Discard)
		c.SetErr(io.Discard)
		return c.Execute()
	}
	err := run("--check")
	if !errors.Is(err, enginecli.ErrDue) || !strings.Contains(err.Error(), "/var/lib/ws/keys/guests/lab/sign.cred") {
		t.Fatalf("keys --check = %v, want lab's key due", err)
	}
	if len(m.Inputs) != 0 {
		t.Errorf("keys --check sealed %d keys, want none", len(m.Inputs))
	}
	if err := run(); err != nil {
		t.Fatal(err)
	}
	for i, seal := range []string{"deploy /var/lib/ws/keys/host/deploy.cred", "sign-lab /var/lib/ws/keys/guests/lab/sign.cred"} {
		m.Results["systemd-creds decrypt --name="+seal+" -"] = effecttest.Result{Out: []byte(m.Inputs[i])}
	}
	if err := run("--check"); err != nil {
		t.Errorf("keys --check after a run = %v, want nothing due", err)
	}
}
