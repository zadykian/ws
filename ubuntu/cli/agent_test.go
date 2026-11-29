package cli

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/pem"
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
const credDir = "/run/credentials/ws-agent@ci.service"

// runServe runs ws ubuntu host agent serve ARGS on m, with $CREDENTIALS_DIRECTORY at dir and
// listeners as the sockets that systemd passed, until ctx ends.
func runServe(ctx context.Context, m *effecttest.Machine, dir string, listeners func() ([]net.Listener, error), args ...string) error {
	getenv := func(name string) string {
		if name == "CREDENTIALS_DIRECTORY" {
			return dir
		}
		return ""
	}
	c := newAgentCmd(enginecli.Env{Machine: m, Getenv: getenv}, listeners)
	c.SetArgs(append([]string{"serve"}, args...))
	c.SetOut(io.Discard)
	c.SetErr(io.Discard)
	return c.ExecuteContext(ctx)
}

// sealedKey puts a made-up P-256 key in the credential sign, and returns its public half.
func sealedKey(t *testing.T, m *effecttest.Machine) ssh.PublicKey {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	block, err := ssh.MarshalPrivateKey(key, "")
	if err != nil {
		t.Fatal(err)
	}
	m.Files[credDir+"/sign"] = pem.EncodeToMemory(block)
	pub, err := ssh.NewPublicKey(&key.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	return pub
}

func TestAgentServeServesTheCredentialOnThePassedSocket(t *testing.T) {
	m := effecttest.NewMachine()
	pub := sealedKey(t, m)
	l, err := net.Listen("unix", filepath.Join(t.TempDir(), "agent.sock"))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- runServe(ctx, m, credDir, func() ([]net.Listener, error) { return []net.Listener{l}, nil }, "sign", "--comment", "ci")
	}()
	conn, err := net.Dial("unix", l.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	keys, err := agent.NewClient(conn).List()
	_ = conn.Close()
	if err != nil || len(keys) != 1 || keys[0].Comment != "ci" || string(keys[0].Blob) != string(pub.Marshal()) {
		t.Errorf("List = %v, %v; want the credential's key, named ci", keys, err)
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
}

func TestAgentServeRefusesWhatSystemdDidNotGive(t *testing.T) {
	m := effecttest.NewMachine()
	sealedKey(t, m)
	none := func() ([]net.Listener, error) { return nil, nil }
	for _, tc := range []struct {
		name, dir, cred, want string
	}{
		{"no directory", "", "sign", "no CREDENTIALS_DIRECTORY"},
		{"a path for a name", credDir, "../sign", "is not of the form"},
		{"no such credential", credDir, "deploy", "deploy"},
		{"no socket", credDir, "sign", "systemd passed 0 sockets"},
	} {
		err := runServe(context.Background(), m, tc.dir, none, tc.cred)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: serve = %v, want an error with %q", tc.name, err, tc.want)
		}
	}
}
