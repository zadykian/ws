//go:build !linux

package local

import (
	"context"
	"errors"
	"os/exec"

	"github.com/zadykian/ws/engine/core/effect"
)

// streamTTY refuses: only a Linux host streams a command through a pseudo-terminal.
func streamTTY(context.Context, *exec.Cmd, effect.StreamSpec) (int, error) {
	return -1, errors.New("a pseudo-terminal is streamed on Linux alone")
}
