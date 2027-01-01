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

// keyFile is one key, made once and sealed, with its .pub. A run never makes a new key over a seal,
// as it would not match GitHub's and the secrets' copies.
type keyFile struct {
	m effect.Machine
	u effect.Units
	k Key
}

// Plan refuses a link at either path before anything reads or writes through it.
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
	if pubErr != nil {
		return append(key, writePub{r: r}), nil
	}
	return append(key, pub...), nil
}

// makeKey makes the key, and its .pub after it, in place of a lone one. An agent loads its key once,
// so one that runs stops first, and its socket starts it again on the new key.
type makeKey struct {
	r  keyFile
	by string
}

func (c makeKey) String() string {
	return "make the key " + c.r.k.cred() + ", sealed by the key " + c.by + ", and stop " + c.r.k.Service + " first where it runs"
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
	st, err := r.u.State(ctx, r.k.Service)
	if err != nil {
		return err
	}
	if st.Active {
		if err := r.u.Stop(ctx, r.k.Service); err != nil {
			return err
		}
	}
	if err := r.m.WriteAtomic(r.k.cred(), cred, effect.Attrs{Mode: credMode}); err != nil {
		return err
	}
	pub, err := ssh.NewPublicKey(&key.PublicKey)
	if err != nil {
		return err
	}
	return r.writePub(pub)
}

// writePub writes the .pub of pub, with the key's comment.
func (r keyFile) writePub(pub ssh.PublicKey) error {
	line := strings.TrimSpace(string(ssh.MarshalAuthorizedKey(pub))) + " " + r.k.Comment + "\n"
	return r.m.WriteAtomic(r.k.pub(), []byte(line), effect.Attrs{Mode: pubMode})
}

// writePub writes a key's .pub again, from the key: the maintainer may have removed it.
type writePub struct{ r keyFile }

func (c writePub) String() string { return "write " + c.r.k.pub() + " from its key" }

func (c writePub) Apply(ctx context.Context) error {
	r := c.r
	// The key passes through ws's memory alone, as it did when ws made it.
	text, err := r.m.Run(ctx, "systemd-creds", "decrypt", "--name="+r.k.Name, r.k.cred(), "-")
	defer clear(text)
	if err != nil {
		return err
	}
	signer, err := ssh.ParsePrivateKey(text)
	if err != nil {
		return fmt.Errorf("read the key %s: %w", r.k.cred(), err)
	}
	return r.writePub(signer.PublicKey())
}
