package effect

import (
	"context"
	"errors"
	"fmt"
	"path"
)

// SecretFile is a file of a secret's directory: its name there, and its bytes.
type SecretFile struct {
	Name string
	Data []byte
}

// WithSecretDir hands secrets to a command as files. It makes dir anew as root at 0700, writes the
// files in order at 0600, and runs f. It removes dir whether f fails or not, on a context that no
// cancel ends. A name that leaves dir is refused. An error never holds a file's bytes.
func WithSecretDir(ctx context.Context, m Machine, dir string, files []SecretFile, f func() error) (err error) {
	for _, file := range files {
		if file.Name == "." || file.Name == ".." || path.Base(file.Name) != file.Name {
			return fmt.Errorf("the secret file name %q leaves its directory", file.Name)
		}
	}
	if err := removeSecretDir(ctx, m, dir); err != nil {
		return err
	}
	defer func() { err = errors.Join(err, removeSecretDir(context.WithoutCancel(ctx), m, dir)) }()
	if err := m.Mkdir(dir, 0o700); err != nil {
		return fmt.Errorf("cannot make %s: %w", dir, err)
	}
	for _, file := range files {
		if err := m.WriteRootFile(path.Join(dir, file.Name), file.Data, 0o600); err != nil {
			return fmt.Errorf("cannot write %s: %w", file.Name, err)
		}
	}
	return f()
}

// removeSecretDir removes dir and what it holds, as root.
func removeSecretDir(ctx context.Context, m Machine, dir string) error {
	if _, err := m.RunRoot(ctx, "rm", "-rf", "--", dir); err != nil {
		return fmt.Errorf("cannot remove %s, which may hold a secret's files: %w: remove it by sudo rm -rf -- %s",
			dir, err, dir)
	}
	return nil
}
