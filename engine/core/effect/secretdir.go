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
func WithSecretDir(ctx context.Context, m Machine, dir string, files []SecretFile, f func() error) error {
	return withDir(ctx, m, dir, files, f, true)
}

// WithUserSecretDir is WithSecretDir as ws's own user, for a command that runs as the user. dir's
// parent must be the user's alone, as macOS's $TMPDIR is.
func WithUserSecretDir(ctx context.Context, m Machine, dir string, files []SecretFile, f func() error) error {
	return withDir(ctx, m, dir, files, f, false)
}

func withDir(ctx context.Context, m Machine, dir string, files []SecretFile, f func() error, root bool) (err error) {
	for _, file := range files {
		if file.Name == "." || file.Name == ".." || path.Base(file.Name) != file.Name {
			return fmt.Errorf("the secret file name %q leaves its directory", file.Name)
		}
	}
	if err := removeSecretDir(ctx, m, dir, root); err != nil {
		return err
	}
	defer func() { err = errors.Join(err, removeSecretDir(context.WithoutCancel(ctx), m, dir, root)) }()
	if err := m.Mkdir(dir, 0o700); err != nil {
		return fmt.Errorf("cannot make %s: %w", dir, err)
	}
	write := m.WriteFile
	if root {
		write = m.WriteRootFile
	}
	for _, file := range files {
		if err := write(path.Join(dir, file.Name), file.Data, 0o600); err != nil {
			return fmt.Errorf("cannot write %s: %w", file.Name, err)
		}
	}
	return f()
}

// removeSecretDir removes dir and what it holds, as root where root is set.
func removeSecretDir(ctx context.Context, m Machine, dir string, root bool) error {
	run, by := m.Run, ""
	if root {
		run, by = m.RunRoot, "sudo "
	}
	if _, err := run(ctx, "rm", "-rf", "--", dir); err != nil {
		return fmt.Errorf("cannot remove %s, which may hold a secret's files: %w: remove it by %srm -rf -- %s",
			dir, err, by, dir)
	}
	return nil
}
