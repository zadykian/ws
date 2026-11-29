// Package agent is the agent role's code. The host holds the keys, and serves each by an ssh
// agent: a guest's to the guest, and its own to itself. ws's own agent serves a sealed key.
package agent

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"net"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"
)

// errFixed is what each call that would change the agent returns. A guest's root could otherwise
// remove the key, or lock it, and stop its own signing until the agent restarts.
var errFixed = errors.New("this agent serves one fixed key: it adds, removes, locks and unlocks none")

// One is an ssh agent of one key, which it lists and signs with alone.
type One struct {
	signer  ssh.Signer
	comment string
}

var _ agent.ExtendedAgent = One{}

// New parses a private key of no passphrase, in PEM, and returns its agent. comment names the key
// in the agent's list, as a .pub's comment does.
func New(key []byte, comment string) (One, error) {
	raw, err := ssh.ParseRawPrivateKey(key)
	if err != nil {
		return One{}, fmt.Errorf("parse the key: %w", err)
	}
	signer, err := ssh.NewSignerFromKey(raw)
	if err != nil {
		return One{}, fmt.Errorf("sign with the key: %w", err)
	}
	return One{signer: signer, comment: comment}, nil
}

// List gives the one key.
func (a One) List() ([]*agent.Key, error) {
	pub := a.signer.PublicKey()
	return []*agent.Key{{Format: pub.Type(), Blob: pub.Marshal(), Comment: a.comment}}, nil
}

// Sign signs data with the key, where key is its public half.
func (a One) Sign(key ssh.PublicKey, data []byte) (*ssh.Signature, error) {
	return a.SignWithFlags(key, data, 0)
}

// SignWithFlags is Sign. The flags choose an RSA key's hash alone, and the key is none.
func (a One) SignWithFlags(key ssh.PublicKey, data []byte, _ agent.SignatureFlags) (*ssh.Signature, error) {
	if !bytes.Equal(key.Marshal(), a.signer.PublicKey().Marshal()) {
		return nil, errors.New("this agent holds no such key")
	}
	return a.signer.Sign(rand.Reader, data)
}

// Signers gives the one key's signer.
func (a One) Signers() ([]ssh.Signer, error) { return []ssh.Signer{a.signer}, nil }

// Add refuses.
func (One) Add(agent.AddedKey) error { return errFixed }

// Remove refuses.
func (One) Remove(ssh.PublicKey) error { return errFixed }

// RemoveAll refuses.
func (One) RemoveAll() error { return errFixed }

// Lock refuses.
func (One) Lock([]byte) error { return errFixed }

// Unlock refuses.
func (One) Unlock([]byte) error { return errFixed }

// Extension knows none.
func (One) Extension(string, []byte) ([]byte, error) { return nil, agent.ErrExtensionUnsupported }

// Serve answers each connection of l by a, until ctx ends, and then closes l. A connection that
// fails ends alone: log takes its error, which holds no key.
func Serve(ctx context.Context, l net.Listener, a One, log func(string)) error {
	stop := context.AfterFunc(ctx, func() { _ = l.Close() })
	defer stop()
	for {
		conn, err := l.Accept()
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return fmt.Errorf("accept: %w", err)
		}
		go func() {
			defer func() { _ = conn.Close() }()
			// ServeAgent ends with an error alone, which is io.EOF where the client closed its end.
			if err := agent.ServeAgent(a, conn); !isEnd(err) {
				log("a connection ended: " + err.Error())
			}
		}()
	}
}

// isEnd tells a client that closed its end from a failure.
func isEnd(err error) bool {
	return errors.Is(err, io.EOF) || errors.Is(err, net.ErrClosed)
}
