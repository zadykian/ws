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
	"github.com/zadykian/ws/engine/core/resource"
)

// pubMode lets anyone read a .pub, as the maintainer puts it on GitHub.
const pubMode fs.FileMode = 0o644

// reset is the runbook's step after a key of the other form, which a run never replaces.
const reset = "a TPM turned on, off or cleared, or a new board, needs the reset of ubuntu/runbook.md#the-keys-reset"

// keyFile is one key, made once in the form f, and a .pub alone is replaced. A key of the other
// form fails: a new key would no longer match GitHub's and the secrets' copies, with no word.
type keyFile struct {
	m        effect.Machine
	u        effect.Units
	k        Key
	f, other form
	gid      int
}

func (r keyFile) Plan(context.Context) ([]resource.Change, error) {
	// A link's own mode never matches, and a change of its owner or mode would reach its target.
	for _, p := range []string{r.k.path(r.other), r.k.path(r.f), r.k.pub()} {
		info, err := r.m.Stat(p)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		if info.Link != "" {
			return nil, fmt.Errorf("%s is a link to %s: replace it with the file itself", p, info.Link)
		}
	}
	if _, err := r.attrs(r.k.path(r.other)); err == nil {
		return nil, fmt.Errorf("%s is a key of the other form, as %s: %s", r.k.path(r.other), r.where(), reset)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	key, keyErr := r.attrs(r.k.path(r.f))
	pub, pubErr := r.attrs(r.k.pub())
	for _, err := range []error{keyErr, pubErr} {
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
	}
	if keyErr != nil {
		return []resource.Change{makeKey{r: r, lonePub: pubErr == nil}}, nil
	}
	var cs []resource.Change
	if want := (effect.Attrs{GID: r.gid, Mode: r.f.mode}); key != want {
		cs = append(cs, setAttrs{m: r.m, path: r.k.path(r.f), a: want})
	}
	if pubErr != nil {
		return append(cs, writePub{r: r}), nil
	}
	if want := (effect.Attrs{GID: r.gid, Mode: pubMode}); pub != want {
		cs = append(cs, setAttrs{m: r.m, path: r.k.pub(), a: want})
	}
	return cs, nil
}

func (r keyFile) attrs(p string) (effect.Attrs, error) { return r.m.RootAttrs(p) }

// where says what the host holds, which picked the form.
func (r keyFile) where() string {
	if r.f == inTPM {
		return "this host has a TPM"
	}
	return "this host has no TPM"
}

// makeKey makes the key, and its .pub after it, and restarts its agent where it runs, as an agent
// loads its key once.
type makeKey struct {
	r       keyFile
	lonePub bool
}

func (c makeKey) String() string {
	what := "make the key " + c.r.k.path(c.r.f) + " in the TPM"
	if c.r.f == sealed {
		what = "make the key " + c.r.k.path(c.r.f) + ", sealed by the host's key"
	}
	if c.lonePub {
		what += ", in place of the lone " + c.r.k.pub()
	}
	return what + ", and restart " + c.r.k.Service + " where it runs"
}

func (c makeKey) Apply(ctx context.Context) error {
	r := c.r
	if c.lonePub {
		// ssh-tpm-keygen asks before it replaces a file, and a stale .pub would name another key.
		if _, err := r.m.RunRoot(ctx, "rm", "-f", "--", r.k.pub()); err != nil {
			return err
		}
	}
	if r.f == inTPM {
		if err := c.inTPM(ctx); err != nil {
			return err
		}
	} else if err := c.sealed(ctx); err != nil {
		return err
	}
	st, err := r.u.State(ctx, r.k.Service)
	if err != nil || !st.Active {
		return err
	}
	return r.u.Restart(ctx, r.k.Service)
}

// inTPM makes a P-256 key in the TPM, with no PIN. Its askpass answers each question with nothing,
// as -N ” means no flag to ssh-tpm-keygen.
func (c makeKey) inTPM(ctx context.Context) error {
	r := c.r
	if _, err := r.m.Run(ctx, "env", "SSH_ASKPASS_REQUIRE=force", "SSH_ASKPASS=/bin/true",
		"ssh-tpm-keygen", "-t", "ecdsa", "-b", "256", "-C", r.k.Comment, "-f", r.k.Dir+"/"+r.k.Name); err != nil {
		return err
	}
	for p, mode := range map[string]fs.FileMode{r.k.path(r.f): r.f.mode, r.k.pub(): pubMode} {
		if err := (setAttrs{m: r.m, path: p, a: effect.Attrs{GID: r.gid, Mode: mode}}).Apply(ctx); err != nil {
			return err
		}
	}
	return nil
}

// sealed makes a P-256 key in memory and seals it by the host's key alone. systemd-creds reads it
// on stdin, so no clear copy touches a disk. The seal's name is the key's, as the service's is.
func (c makeKey) sealed(ctx context.Context) error {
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
	cred, err := r.m.RunInput(ctx, plain, "systemd-creds", "encrypt", "--with-key=host", "--name="+r.k.Name, "-", "-")
	if err != nil {
		return err
	}
	if err := r.m.WriteAtomic(r.k.path(r.f), cred, effect.Attrs{GID: r.gid, Mode: r.f.mode}); err != nil {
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
	return r.m.WriteAtomic(r.k.pub(), []byte(line), effect.Attrs{GID: r.gid, Mode: pubMode})
}

// writePub writes a key's .pub again, from the key: the maintainer may have removed it.
type writePub struct{ r keyFile }

func (c writePub) String() string { return "write " + c.r.k.pub() + " from its key" }

func (c writePub) Apply(ctx context.Context) error {
	r := c.r
	var text []byte
	var err error
	if r.f == inTPM {
		text, err = r.m.Run(ctx, "ssh-tpm-keygen", "--print-pubkey", r.k.path(r.f))
	} else {
		// The key passes through ws's memory alone, as it did when ws made it.
		text, err = r.m.Run(ctx, "systemd-creds", "decrypt", "--name="+r.k.Name, r.k.path(r.f), "-")
		defer clear(text)
	}
	if err != nil {
		return err
	}
	var pub ssh.PublicKey
	if r.f == inTPM {
		pub, _, _, _, err = ssh.ParseAuthorizedKey(text)
	} else {
		var signer ssh.Signer
		if signer, err = ssh.ParsePrivateKey(text); err == nil {
			pub = signer.PublicKey()
		}
	}
	if err != nil {
		return fmt.Errorf("read the key %s: %w", r.k.path(r.f), err)
	}
	return r.writePub(pub)
}

// setAttrs sets a file's owner and mode.
type setAttrs struct {
	m    effect.Machine
	path string
	a    effect.Attrs
}

func (c setAttrs) String() string {
	return fmt.Sprintf("set owner %d:%d and mode %o of %s", c.a.UID, c.a.GID, c.a.Mode, c.path)
}

func (c setAttrs) Apply(context.Context) error {
	if err := c.m.Chown(c.path, c.a.UID, c.a.GID); err != nil {
		return err
	}
	return c.m.Chmod(c.path, c.a.Mode)
}
