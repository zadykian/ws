package sshagent

import (
	"context"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"
)

// keyDir makes a key in a directory of its own, and returns the directory and the public half.
func keyDir(t *testing.T) (string, ssh.PublicKey) {
	key, pub := newKey(t)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "sign"), key, 0o600); err != nil {
		t.Fatal(err)
	}
	return dir, pub
}

func TestTheTPMsAgentSignsTheRequestThatStartsIt(t *testing.T) {
	t.Parallel()
	dir, pub := keyDir(t)
	l, err := net.Listen("unix", filepath.Join(t.TempDir(), "agent.sock"))
	if err != nil {
		t.Fatal(err)
	}
	// As systemd's socket does, l takes the connection and its request before the service runs.
	client := agent.NewClient(dial(t, l.Addr().String()))
	data := []byte("a session to sign")
	signed := make(chan error, 1)
	go func() {
		sig, err := client.Sign(pub, data)
		if err == nil {
			err = pub.Verify(data, sig)
		}
		signed <- err
	}()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- serveBehind(ctx, l, []string{os.Args[0], lateAgent, dir}, t.Output(), func(line string) { t.Log(line) })
	}()
	if err := <-signed; err != nil {
		t.Errorf("the first request: %v, want it signed", err)
	}
	keys, err := client.List()
	if err != nil || len(keys) != 1 || keys[0].Comment != "ci" || string(keys[0].Marshal()) != string(pub.Marshal()) {
		t.Errorf("List = %v, %v; want the one key, named ci", keys, err)
	}
	if err := client.RemoveAll(); err == nil {
		t.Error("a removal of every key passed, want it refused")
	}
	cancel()
	if err := <-done; err != nil {
		t.Errorf("serveBehind = %v, want nil once its context ends", err)
	}
}

func TestTheTPMsAgentEndsWithSSHTPMAgent(t *testing.T) {
	t.Parallel()
	dir, pub := keyDir(t)
	for _, tc := range []struct {
		name string
		argv []string
		want []string
	}{
		{"none installed", []string{filepath.Join(dir, "none")}, []string{"no such file"}},
		{"it ends first", []string{os.Args[0], lateAgent, filepath.Join(dir, "none")}, []string{"gives no key", "ended: exit status 1"}},
		{"it ends later", []string{os.Args[0], dyingAgent, dir}, []string{"ended: exit status 3"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			l, err := net.Listen("unix", filepath.Join(t.TempDir(), "agent.sock"))
			if err != nil {
				t.Fatal(err)
			}
			conn := dial(t, l.Addr().String())
			go func() { _, _ = agent.NewClient(conn).Sign(pub, []byte("data")) }()
			done := make(chan error, 1)
			go func() { done <- serveBehind(context.Background(), l, tc.argv, t.Output(), func(string) {}) }()
			select {
			case err := <-done:
				for _, want := range tc.want {
					if err == nil || !strings.Contains(err.Error(), want) {
						t.Errorf("serveBehind = %v, want an error with %q", err, want)
					}
				}
			case <-time.After(10 * time.Second):
				t.Fatal("serveBehind outlived its agent")
			}
		})
	}
}

// A client's connection waits in the socket until systemd's limit of five starts closes it, so five
// starts that get no key fit in the limit's interval.
func TestFiveStartsWithNoKeyTripTheLimit(t *testing.T) {
	t.Parallel()
	const line, interval = "\nStartLimitIntervalSec=2min\n", 2 * time.Minute
	if five := 5 * (readyTime + stopTime); five >= interval {
		t.Errorf("five starts take %v, want less than %v", five, interval)
	}
	for _, service := range []string{"ws-ssh-agent-host.service.tpm", "ws-ssh-agent@.service.tpm"} {
		text, err := fs.ReadFile(os.DirFS("files"), service)
		if err != nil {
			t.Fatal(err)
		}
		if unit, _, _ := strings.Cut(string(text), "[Service]"); !strings.Contains(unit, line) {
			t.Errorf("%s: [Unit] lacks %q", service, line)
		}
	}
}
