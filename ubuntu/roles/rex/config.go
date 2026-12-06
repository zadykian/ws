package rex

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"path"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/engine/core/resource/account"
	"github.com/zadykian/ws/ubuntu/handles"
)

// The files of root's Rex that ws writes, and the stamp of the two as the last reload read them.
// Rex reads its config at its start and at rex config reload alone.
const (
	Module = "/etc/ws/rex.lua"
	Init   = "/root/.config/rex/init.lua"
	Stamp  = "/var/lib/ws/rex-config.sha256"
)

// exitStopped is the status of rex server status where no server answers.
const exitStopped = 1

// Config has a running Rex server read its config again where the module or init.lua changed
// since the stamp. A fork runs no server of its own, so it plans nothing there.
type Config struct {
	M    effect.Machine
	User account.User
}

// reloadConfig runs the reload where a server answers, then writes the stamp.
type reloadConfig struct {
	c    Config
	want []byte
}

func (reloadConfig) String() string {
	return "reload root's Rex config, which it reads at its start alone"
}

// Apply reloads where rex server status exits 0. Where it exits 1 the server reads both files at
// its start, and any other exit fails. A failed reload leaves the stamp, so it stays due.
func (r reloadConfig) Apply(ctx context.Context) error {
	_, err := r.c.User.Output(ctx, r.c.M, "rex", "server", "status")
	var exit interface{ ExitCode() int }
	switch {
	case err == nil:
		if err := r.c.User.Pass(ctx, r.c.M, "rex", "config", "reload"); err != nil {
			return err
		}
	case errors.As(err, &exit) && exit.ExitCode() == exitStopped:
	default:
		return fmt.Errorf("rex server status: %w", err)
	}
	if err := r.c.M.Mkdir(path.Dir(Stamp), 0o755); err != nil && !errors.Is(err, fs.ErrExist) {
		return err
	}
	return r.c.M.WriteAtomic(Stamp, r.want, effect.Attrs{UID: 0, GID: 0, Mode: 0o644})
}

// Plan plans the reload where the stamp differs from the SHA-256 of the module and of init.lua, a
// missing file counting as an empty one.
func (c Config) Plan(context.Context) ([]resource.Change, error) {
	if _, err := c.M.Stat(handles.ForkMark); err == nil {
		return nil, nil
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	var want bytes.Buffer
	for _, p := range []string{Module, Init} {
		text, err := c.M.ReadFile(p)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		fmt.Fprintf(&want, "%x  %s\n", sha256.Sum256(text), p)
	}
	have, err := c.M.ReadFile(Stamp)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	if bytes.Equal(have, want.Bytes()) {
		return nil, nil
	}
	return []resource.Change{reloadConfig{c, want.Bytes()}}, nil
}
