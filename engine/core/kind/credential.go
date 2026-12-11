package kind

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
)

// SealedDir is systemd's directory of sealed credentials, where LoadCredentialEncrypted= finds
// one by its name alone.
const SealedDir = "/etc/credstore.encrypted"

// credentialMode keeps a sealed credential root's alone, as systemd's tmpfiles keeps its directory.
const credentialMode fs.FileMode = 0o600

// SealKey is the key that systemd-creds seals by: the host's and the TPM's where the machine has
// a TPM, the host's alone where not. Never auto, which decides anew at each seal, unseen.
func SealKey(m effect.Machine) string {
	if HasTPM(m) {
		return "host+tpm2"
	}
	return "host"
}

// credentialSpec is a unit of the kind credential: an input of the run, sealed by systemd-creds
// as SealedDir/NAME, NAME the unit's own.
type credentialSpec struct {
	base
	// Envvar names the input, a variable that the side hides, as envvar's NAME does. A credential
	// takes it.
	Envvar string `toml:"envvar"`
	// Hint ends the error of a credential that does not open: the steps of its reset.
	Hint string `toml:"hint"`
	name string
}

// named gives the unit its own name, which is the credential's.
func (s credentialSpec) named(name string) unitKind {
	s.name = name
	return s
}

func (s credentialSpec) parts(e Env, _ fs.FS) (func(context.Context) ([]resource.Resource, error), error) {
	if s.Envvar == "" {
		return nil, errors.New("a credential takes envvar, the input it seals")
	}
	// A variable that the side does not hide has no value of the run's, but a shell's stale one. A
	// side that hides none reads no input, and its credential plans nothing, as a spec's test may.
	if e.Hidden != nil && !slices.Contains(e.Hidden, s.Envvar) {
		return nil, fmt.Errorf("envvar %s is no input that the side hides", s.Envvar)
	}
	r := credential{e: e, name: s.name, envvar: s.Envvar, hint: s.Hint}
	return func(context.Context) ([]resource.Resource, error) { return []resource.Resource{r}, nil }, nil
}

// credential seals the run's input. Each seal differs, so its plan opens the file and compares.
type credential struct {
	e                  Env
	name, envvar, hint string
}

func (r credential) path() string { return path.Join(SealedDir, r.name) }

func (r credential) Plan(ctx context.Context) ([]resource.Change, error) {
	value, set := r.e.input(r.envvar)
	// A run without the inputs keeps the credential, as mise keeps a secret file.
	if !set {
		return nil, nil
	}
	a, err := r.e.M.RootAttrs(r.path())
	if errors.Is(err, fs.ErrNotExist) {
		if value == "" {
			return nil, nil
		}
		return []resource.Change{sealCredential{r: r, value: value, key: SealKey(r.e.M), missing: true}}, nil
	}
	if err != nil {
		return nil, err
	}
	if value == "" {
		return []resource.Change{removeCredential{r}}, nil
	}
	plain, err := r.e.M.Run(ctx, "systemd-creds", "decrypt", "--name="+r.name, "--newline=no", r.path(), "-")
	defer clear(plain)
	if err != nil {
		// A new seal over it would hide what changed: a TPM gone would give a host's key alone.
		return nil, fmt.Errorf("the credential %s does not open, and stays as it is: %w%s", r.path(), err, r.hintText())
	}
	if !bytes.Equal(plain, []byte(value)) {
		return []resource.Change{sealCredential{r: r, value: value, key: SealKey(r.e.M)}}, nil
	}
	if want := (effect.Attrs{Mode: credentialMode}); a != want {
		return []resource.Change{credentialAttrs{r}}, nil
	}
	return nil, nil
}

func (r credential) hintText() string {
	if r.hint == "" {
		return ""
	}
	return ": " + r.hint
}

// sealCredential seals the value to a pending file, which replaces the credential whole. The value
// goes on stdin alone, and its headline names the input, never the value.
type sealCredential struct {
	r       credential
	value   string
	key     string
	missing bool
}

func (c sealCredential) String() string {
	what := "seal " + c.r.envvar + " anew"
	if c.missing {
		what = "seal " + c.r.envvar
	}
	return what + " as " + c.r.path() + ", by the key " + c.key
}

func (c sealCredential) Apply(ctx context.Context) error {
	m := c.r.e.M
	if _, err := m.Stat(SealedDir); errors.Is(err, fs.ErrNotExist) {
		if err := m.Mkdir(SealedDir, 0o700); err != nil {
			return err
		}
	} else if err != nil {
		return err
	}
	sealed, err := m.RunInput(ctx, []byte(c.value), "systemd-creds", "encrypt", "--with-key="+c.key, "--name="+c.r.name, "-", "-")
	if err != nil {
		return err
	}
	return m.WriteAtomic(c.r.path(), sealed, effect.Attrs{Mode: credentialMode})
}

// removeCredential removes the credential of an input set empty.
type removeCredential struct{ r credential }

func (c removeCredential) String() string {
	return "remove " + c.r.path() + ", as " + c.r.envvar + " is empty"
}

func (c removeCredential) Apply(ctx context.Context) error {
	_, err := c.r.e.M.RunRoot(ctx, "rm", "-f", "--", c.r.path())
	return err
}

// credentialAttrs sets a credential root's and 0600 again.
type credentialAttrs struct{ r credential }

func (c credentialAttrs) String() string {
	return fmt.Sprintf("set owner 0:0 and mode %o of %s", credentialMode, c.r.path())
}

func (c credentialAttrs) Apply(context.Context) error {
	if err := c.r.e.M.Chown(c.r.path(), 0, 0); err != nil {
		return err
	}
	return c.r.e.M.Chmod(c.r.path(), credentialMode)
}
