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
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// credDir is the service's directory of credentials in these tests.
const credDir = "/run/credentials/ws-ssh-agent@ci.service"

// runServe runs ws ubuntu host sshagent serve ARGS on m, with $CREDENTIALS_DIRECTORY at dir and
// listeners as the sockets that systemd passed, until ctx ends. Its standard error goes to stderr.
func runServe(ctx context.Context, m *effecttest.Machine, dir string, stderr io.Writer, listeners func() ([]net.Listener, error), args ...string) error {
	getenv := func(name string) string {
		if name == "CREDENTIALS_DIRECTORY" {
			return dir
		}
		return ""
	}
	c := newSSHAgentCmd(enginecli.Env{Machine: m, Getenv: getenv}, &effecttest.Units{}, listeners)
	c.SetArgs(append([]string{"serve"}, args...))
	c.SetOut(io.Discard)
	c.SetErr(stderr)
	return c.ExecuteContext(ctx)
}

// sealedKey puts a made-up P-256 key in the credential sign-ci, and returns its public half.
func sealedKey(t *testing.T, m *effecttest.Machine) ssh.PublicKey {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	block, err := ssh.MarshalPrivateKey(key, "")
	if err != nil {
		t.Fatal(err)
	}
	m.Files[credDir+"/sign-ci"] = pem.EncodeToMemory(block)
	pub, err := ssh.NewPublicKey(&key.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	return pub
}

func TestSSHAgentServesTheCredentialOnThePassedSocket(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	pub := sealedKey(t, m)
	l, err := net.Listen("unix", filepath.Join(t.TempDir(), "agent.sock"))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	var stderr syncBuffer
	done := make(chan error, 1)
	go func() {
		done <- runServe(ctx, m, credDir, &stderr, func() ([]net.Listener, error) { return []net.Listener{l}, nil }, "sign-ci", "--comment", "ci")
	}()
	conn, err := net.Dial("unix", l.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	client := agent.NewClient(conn)
	keys, err := client.List()
	if err != nil || len(keys) != 1 || keys[0].Comment != "ci" || string(keys[0].Blob) != string(pub.Marshal()) {
		t.Errorf("List = %v, %v; want the credential's key, named ci", keys, err)
	}
	// An extension that the agent lacks is no refusal, as ssh asks for one at each login.
	if _, err := client.Extension("session-bind@openssh.com", nil); !errors.Is(err, agent.ErrExtensionUnsupported) {
		t.Errorf("Extension = %v, want it unsupported", err)
	}
	if err := client.Lock([]byte("x")); err == nil {
		t.Error("Lock passed, want it refused")
	}
	// An answer on the same connection comes after the refusal's line.
	if _, err := client.List(); err != nil {
		t.Errorf("List after the refusal = %v, want the key", err)
	}
	_ = conn.Close()
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("serve = %v, want nil once it stops", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("serve did not stop with its context")
	}
	if got := stderr.String(); got != "guest=ci refused a request of type 22\n" {
		t.Errorf("the journal took %q, want the refused lock's line alone", got)
	}
}

func TestSSHAgentServeRefusesWhatSystemdDidNotGive(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	sealedKey(t, m)
	none := func() ([]net.Listener, error) { return nil, nil }
	for _, tc := range []struct {
		name, dir, cred, want string
	}{
		{"no directory", "", "sign-ci", "no CREDENTIALS_DIRECTORY"},
		{"a path for a name", credDir, "../sign", "is not of the form"},
		{"no such credential", credDir, "deploy", "deploy"},
		{"no socket", credDir, "sign-ci", "systemd passed 0 sockets"},
	} {
		err := runServe(context.Background(), m, tc.dir, io.Discard, none, tc.cred)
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
	u := &effecttest.Units{}
	run := func(args ...string) error {
		c := newSSHAgentCmd(enginecli.Env{Machine: m}, u, nil)
		c.SetArgs(append([]string{"keys"}, args...))
		c.SetOut(io.Discard)
		c.SetErr(io.Discard)
		return c.Execute()
	}
	err := run("--check")
	if !errors.Is(err, enginecli.ErrDue) || !strings.Contains(err.Error(), "/var/lib/ws/keys/guests/lab/sign.cred") {
		t.Fatalf("keys --check = %v, want lab's key due", err)
	}
	if len(m.Inputs) != 0 || len(u.Calls) != 0 {
		t.Errorf("keys --check sealed %d keys and called %q, want nothing", len(m.Inputs), u.Calls)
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
