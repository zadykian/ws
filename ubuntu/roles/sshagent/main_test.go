package sshagent

import (
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"
)

// lateAgent and dyingAgent are the first argument under which the test's binary stands for
// ssh-tpm-agent, whose keys sit in a TPM. A dying one ends at its first signature.
const (
	lateAgent  = "late-agent"
	dyingAgent = "dying-agent"
)

// TestMain runs the tests, or the stand-in for ssh-tpm-agent over the directory that comes last.
func TestMain(m *testing.M) {
	if len(os.Args) != 3 || os.Args[1] != lateAgent && os.Args[1] != dyingAgent {
		os.Exit(m.Run())
	}
	if err := standIn(os.Args[2], os.Args[1] == dyingAgent); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// standIn serves the key of dir on the socket passed to it. It takes the key in after its first
// request, as ssh-tpm-agent 0.8.0 may do.
func standIn(dir string, dies bool) error {
	if os.Getenv("LISTEN_FDS") != "1" {
		return errors.New("no socket was passed")
	}
	l, err := net.FileListener(os.NewFile(3, "agent.sock"))
	if err != nil {
		return err
	}
	text, err := os.ReadFile(filepath.Join(dir, "sign")) //nolint:gosec // the test's own key
	if err != nil {
		return err
	}
	key, err := ssh.ParseRawPrivateKey(text)
	if err != nil {
		return err
	}
	a := &late{Agent: agent.NewKeyring(), key: agent.AddedKey{PrivateKey: key, Comment: "ci"}, dies: dies}
	for {
		conn, err := l.Accept()
		if err != nil {
			return err
		}
		go func() { _ = agent.ServeAgent(a, conn) }()
	}
}

// late holds no key until its first request ended.
type late struct {
	agent.Agent
	key   agent.AddedKey
	dies  bool
	asked bool
}

func (a *late) load() {
	if !a.asked {
		a.asked = true
		_ = a.Add(a.key)
	}
}

func (a *late) List() ([]*agent.Key, error) {
	defer a.load()
	return a.Agent.List()
}

func (a *late) Sign(key ssh.PublicKey, data []byte) (*ssh.Signature, error) {
	if a.dies {
		os.Exit(3)
	}
	defer a.load()
	return a.Agent.Sign(key, data)
}
