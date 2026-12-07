package daemon

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/zadykian/ws/engine/core/effect"
	incusrole "github.com/zadykian/ws/ubuntu/roles/incus"
)

// The bounds of Incus's commands: a list of 256 forks, a copy and a first boot may take a while.
const (
	listLimit   = 60 * time.Second
	copyLimit   = 10 * time.Minute
	startLimit  = 10 * time.Minute
	stopLimit   = 5 * time.Minute
	deleteLimit = 5 * time.Minute
	editLimit   = time.Minute
	readyLimit  = 15 * time.Minute
)

// pushText writes text as root's file of mode 0444 at path, a fork's file by the stopped
// instance's name, bounded by editLimit.
func pushText(ctx context.Context, m effect.Machine, path, text string) error {
	bounded, cancel := context.WithTimeout(ctx, editLimit)
	defer cancel()
	_, err := m.RunInput(bounded, []byte(text), "incus", "file", "push",
		"--uid", "0", "--gid", "0", "--mode", "0444", "-", path)
	return err
}

// Instance is an instance as the incus role reads incus list's output.
type Instance = incusrole.Instance

// incus runs incus with args, bounded by limit.
func incus(ctx context.Context, m effect.Machine, limit time.Duration, args ...string) ([]byte, error) {
	bounded, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	out, err := m.Run(bounded, "incus", args...)
	if err != nil {
		return out, fmt.Errorf("incus %s: %w", strings.Join(args[:min(len(args), 4)], " "), err)
	}
	return out, nil
}

// waitReady returns once the instance's boot and cloud-init are over, by the incus role's script.
// cloud-init's first run in a fork gives it its hostname and host keys. A status of 2 is cloud-init's
// recoverable error, which is over too.
func waitReady(ctx context.Context, m effect.Machine, name string) error {
	exit, errs, err := inFork(ctx, m, readyLimit, nil, name, "sh", "-c", incusrole.ReadyScript)
	switch {
	case err != nil:
		return fmt.Errorf("the fork %s is not ready: %w", name, err)
	case exit != 0 && exit != 2:
		return fmt.Errorf("the fork %s is not ready, as its boot or cloud-init failed: exit %d: %q", name, exit, bytes.TrimSpace(errs))
	}
	return nil
}

// outputCap bounds what the service keeps of a command in a fork, whose programs are the guest's.
const outputCap = 64 << 10

// inFork runs argv in the fork by incus exec, bounded by limit, and returns its exit code and the
// first outputCap bytes of its standard error. Its standard output goes to stdout, nil for none.
func inFork(ctx context.Context, m effect.Machine, limit time.Duration, stdout io.Writer, name string, argv ...string) (int, []byte, error) {
	streams, ok := m.(effect.Streams)
	if !ok {
		return -1, nil, errors.New("the service's machine streams no command")
	}
	bounded, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	errs := &capped{max: outputCap}
	exit, err := streams.Stream(bounded, effect.StreamSpec{Stdout: stdout, Stderr: errs}, "incus", append([]string{"exec", name, "--"}, argv...)...)
	if err != nil {
		return exit, errs.buf, fmt.Errorf("incus exec %s: %w", name, err)
	}
	return exit, errs.buf, nil
}

// capped keeps the first max bytes written to it, and drops the rest, which over records.
type capped struct {
	buf  []byte
	max  int
	over bool
}

func (c *capped) Write(p []byte) (int, error) {
	room := max(c.max-len(c.buf), 0)
	c.buf = append(c.buf, p[:min(len(p), room)]...)
	c.over = c.over || len(p) > room
	return len(p), nil
}

// Instances lists every instance that Incus holds, by the incus role's list within listLimit, as
// the role sets no bound. The service is root, so it runs incus itself.
func Instances(ctx context.Context, m effect.Machine) ([]Instance, error) {
	bounded, cancel := context.WithTimeout(ctx, listLimit)
	defer cancel()
	return incusrole.Instances(bounded, m)
}
