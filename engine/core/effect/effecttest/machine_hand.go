package effecttest

import (
	"context"
	"slices"
	"strings"

	"github.com/zadykian/ws/engine/core/effect"
)

// Hand returns the Machine whose commands record in Handed the names they keep, and run as this
// machine's do.
func (m *Machine) Hand(names []string) effect.Machine {
	return handing{m, slices.Clone(names)}
}

// handing is a Machine of Hand's: its commands note their names, then run on the Machine.
type handing struct {
	*Machine
	names []string
}

func (h handing) note(name string, args []string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.Handed == nil {
		h.Handed = map[string][]string{}
	}
	h.Handed[strings.Join(append([]string{name}, args...), " ")] = h.names
}

func (h handing) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	h.note(name, args)
	return h.Machine.Run(ctx, name, args...)
}

func (h handing) RunGroup(ctx context.Context, name string, args ...string) ([]byte, error) {
	h.note(name, args)
	return h.Machine.RunGroup(ctx, name, args...)
}

func (h handing) RunInput(ctx context.Context, stdin []byte, name string, args ...string) ([]byte, error) {
	h.note(name, args)
	return h.Machine.RunInput(ctx, stdin, name, args...)
}

func (h handing) RunRoot(ctx context.Context, name string, args ...string) ([]byte, error) {
	h.note(name, args)
	return h.Machine.RunRoot(ctx, name, args...)
}

func (h handing) RunShown(ctx context.Context, root bool, name string, args ...string) ([]byte, error) {
	h.note(name, args)
	return h.Machine.RunShown(ctx, root, name, args...)
}

func (h handing) PassInput(ctx context.Context, stdin []byte, name string, args ...string) error {
	h.note(name, args)
	return h.Machine.PassInput(ctx, stdin, name, args...)
}

func (h handing) PassLines(ctx context.Context, stdin []byte, take func(line string) bool, name string, args ...string) error {
	h.note(name, args)
	return h.Machine.PassLines(ctx, stdin, take, name, args...)
}

func (h handing) Pass(ctx context.Context, root bool, name string, args ...string) error {
	h.note(name, args)
	return h.Machine.Pass(ctx, root, name, args...)
}

func (h handing) Exec(name string, args, env []string) error {
	h.note(name, args)
	return h.Machine.Exec(name, args, env)
}
