package sshagent

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/pem"
	"net"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"
)

// newKey makes a P-256 key, in PEM as ws seals it, and its public half.
func newKey(t *testing.T) ([]byte, ssh.PublicKey) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	block, err := ssh.MarshalPrivateKey(key, "")
	if err != nil {
		t.Fatal(err)
	}
	pub, err := ssh.NewPublicKey(&key.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	return pem.EncodeToMemory(block), pub
}

// serving serves a on a socket of its own, and returns a client of it.
func serving(t *testing.T, a One) agent.ExtendedAgent {
	return agent.NewClient(dial(t, listening(t, func(ctx context.Context, l net.Listener, log func(string)) error {
		return Serve(ctx, l, a, log)
	})))
}

// listening runs serve on a socket of its own, until the test ends, and returns the socket.
func listening(t *testing.T, serve func(context.Context, net.Listener, func(string)) error) string {
	l, err := net.Listen("unix", filepath.Join(t.TempDir(), "agent.sock"))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- serve(ctx, l, func(line string) { t.Log(line) }) }()
	t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil {
			t.Errorf("Serve = %v, want nil once its context ends", err)
		}
	})
	return l.Addr().String()
}

// dial connects to the socket until the test ends.
func dial(t *testing.T, sock string) net.Conn {
	conn, err := net.Dial("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

func TestTheAgentListsAndSignsWithItsKey(t *testing.T) {
	t.Parallel()
	key, pub := newKey(t)
	a, err := New(key, "ci")
	if err != nil {
		t.Fatal(err)
	}
	client := serving(t, a)
	keys, err := client.List()
	if err != nil || len(keys) != 1 || keys[0].Comment != "ci" || string(keys[0].Marshal()) != string(pub.Marshal()) {
		t.Fatalf("List = %v, %v; want the one key, named ci", keys, err)
	}
	data := []byte("a session to sign")
	sig, err := client.Sign(pub, data)
	if err != nil {
		t.Fatal(err)
	}
	if err := pub.Verify(data, sig); err != nil {
		t.Errorf("the signature does not verify: %v", err)
	}
	if sig, err := client.SignWithFlags(pub, data, agent.SignatureFlagRsaSha256); err != nil || pub.Verify(data, sig) != nil {
		t.Errorf("SignWithFlags = %v, want a signature that verifies", err)
	}
	_, other := newKey(t)
	if _, err := client.Sign(other, data); err == nil {
		t.Error("Sign with another key passed, want it refused")
	}
}

func TestTheAgentRefusesToChange(t *testing.T) {
	t.Parallel()
	key, _ := newKey(t)
	a, err := New(key, "ci")
	if err != nil {
		t.Fatal(err)
	}
	client := serving(t, a)
	keys, err := client.List()
	if err != nil {
		t.Fatal(err)
	}
	extra, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	for name, call := range map[string]func() error{
		"add":        func() error { return client.Add(agent.AddedKey{PrivateKey: extra}) },
		"remove":     func() error { return client.Remove(keys[0]) },
		"remove all": client.RemoveAll,
		"lock":       func() error { return client.Lock([]byte("x")) },
		"unlock":     func() error { return client.Unlock([]byte("x")) },
	} {
		if err := call(); err == nil {
			t.Errorf("%s passed, want it refused", name)
		}
	}
	if got, err := client.List(); err != nil || len(got) != 1 || string(got[0].Blob) != string(keys[0].Blob) {
		t.Errorf("List after the refusals = %v, %v; want the key still", got, err)
	}
}

// failing fails its first Accept as a process out of files does, and then accepts from its own.
type failing struct {
	net.Listener
	failed bool
}

func (f *failing) Accept() (net.Conn, error) {
	if !f.failed {
		f.failed = true
		return nil, &net.OpError{Op: "accept", Net: "unix", Err: os.NewSyscallError("accept4", syscall.EMFILE)}
	}
	return f.Listener.Accept()
}

func TestTheAgentOutlivesAFailedAccept(t *testing.T) {
	t.Parallel()
	key, _ := newKey(t)
	a, err := New(key, "ci")
	if err != nil {
		t.Fatal(err)
	}
	conn := dial(t, listening(t, func(ctx context.Context, l net.Listener, log func(string)) error {
		return Serve(ctx, &failing{Listener: l}, a, log)
	}))
	if err := conn.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if keys, err := agent.NewClient(conn).List(); err != nil || len(keys) != 1 {
		t.Errorf("List after a failed accept = %v, %v; want the key", keys, err)
	}
}

func TestNewRefusesWhatIsNoKey(t *testing.T) {
	t.Parallel()
	if _, err := New([]byte("no key"), "ci"); err == nil {
		t.Error("New of no key passed, want an error")
	}
}
