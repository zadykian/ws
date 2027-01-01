package sshagent

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/pem"
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"golang.org/x/crypto/ssh"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/engine/core/resource/file"
)

// credMode keeps a sealed key root's alone, and pubMode is that of any .pub.
const (
	credMode fs.FileMode = 0o600
	pubMode  fs.FileMode = 0o644
)

// reset names both mends of a seal that does not open: of the one key, as a run makes a key whose
// file is missing, and of them all.
const reset = "where this key alone does not open, remove it and its .pub, run ws ubuntu host setup, then enroll " +
	"again; where none opens, as after a cleared TPM or a new board, see ubuntu/runbook.md#the-keys-reset"

// keyFile is one key, made once and sealed, with its .pub. A seal that does not open fails the run: a
// new key over it would not match GitHub's copy.
type keyFile struct {
	m effect.Machine
	u effect.Units
	k Key
}

// Plan refuses a link at either path before anything reads or writes through it. It opens the seal, as
// the key's agent would otherwise be the first to fail on it.
func (r keyFile) Plan(ctx context.Context) ([]resource.Change, error) {
	key, keyErr := file.Owned{M: r.m, Path: r.k.cred(), Mode: credMode}.Plan(ctx)
	pub, pubErr := file.Owned{M: r.m, Path: r.k.pub(), Mode: pubMode}.Plan(ctx)
	for _, err := range []error{keyErr, pubErr} {
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
	}
	if keyErr != nil {
		return []resource.Change{makeKey{r: r, by: kind.SealKey(r.m)}}, nil
	}
	line, err := r.open(ctx)
	if err != nil {
		return nil, err
	}
	if pubErr == nil {
		held, err := r.m.ReadFile(r.k.pub())
		if err != nil {
			return nil, err
		}
		if string(held) == line {
			return append(key, pub...), nil
		}
	}
	return append(key, writePub{r: r, line: line}), nil
}

// open opens the seal, and returns the .pub's line of its key. The key passes through ws's memory
// alone, as it did when ws made it.
func (r keyFile) open(ctx context.Context) (string, error) {
	text, err := r.m.Run(ctx, "systemd-creds", "decrypt", "--name="+r.k.Name, r.k.cred(), "-")
	defer clear(text)
	if err != nil {
		return "", fmt.Errorf("the key %s does not open, and stays: %w: %s", r.k.cred(), err, reset)
	}
	signer, err := ssh.ParsePrivateKey(text)
	if err != nil {
		return "", fmt.Errorf("the seal %s holds no ssh key, and stays: %w: %s", r.k.cred(), err, reset)
	}
	return r.pubLine(signer.PublicKey()), nil
}

// makeKey makes the key, and its .pub after it, in place of a lone one.
type makeKey struct {
	r  keyFile
	by string
}

func (c makeKey) String() string {
	text := "make the key " + c.r.k.cred() + ", sealed by the key " + c.by
	if c.r.k.Service == "" {
		return text
	}
	return text + ", and stop " + c.r.k.Service + " first where it runs"
}

// Apply makes a P-256 key in memory and seals it. systemd-creds reads it on stdin, so no clear copy
// touches a disk. The seal's name is the key's, as the service's is.
func (c makeKey) Apply(ctx context.Context) error {
	r := c.r
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return err
	}
	block, err := ssh.MarshalPrivateKey(key, r.k.Comment)
	if err != nil {
		return err
	}
	plain := pem.EncodeToMemory(block)
	defer clear(plain)
	cred, err := r.m.RunInput(ctx, plain, "systemd-creds", "encrypt", "--with-key="+c.by, "--name="+r.k.Name, "-", "-")
	if err != nil {
		return err
	}
	// A stop that fails leaves no seal, so the next run makes the key again.
	if err := r.stopAgent(ctx); err != nil {
		return err
	}
	if err := r.m.WriteAtomic(r.k.cred(), cred, effect.Attrs{Mode: credMode}); err != nil {
		return err
	}
	pub, err := ssh.NewPublicKey(&key.PublicKey)
	if err != nil {
		return err
	}
	return writePub{r: r, line: r.pubLine(pub)}.Apply(ctx)
}

// stopAgent stops the key's agent where one runs. An agent loads its key once, and its socket starts
// it again on the new key.
func (r keyFile) stopAgent(ctx context.Context) error {
	if r.k.Service == "" {
		return nil
	}
	st, err := r.u.State(ctx, r.k.Service)
	if err != nil || !st.Active {
		return err
	}
	return r.u.Stop(ctx, r.k.Service)
}

// pubLine is the .pub's line of pub, with the key's comment.
func (r keyFile) pubLine(pub ssh.PublicKey) string {
	return strings.TrimSpace(string(ssh.MarshalAuthorizedKey(pub))) + " " + r.k.Comment + "\n"
}

// writePub writes the key's .pub, which a hand may have removed or changed.
type writePub struct {
	r    keyFile
	line string
}

func (c writePub) String() string { return "write " + c.r.k.pub() + " from its key" }

// Apply replaces the .pub whole.
func (c writePub) Apply(context.Context) error {
	return c.r.m.WriteAtomic(c.r.k.pub(), []byte(c.line), effect.Attrs{Mode: pubMode})
}
