//go:build unix

package cli

import (
	"os"
	"os/signal"
	"syscall"
)

// Resizes is SIGWINCH, which the kernel sends as the terminal's size changes.
func (stdinConsole) Resizes() (<-chan struct{}, func()) {
	sig := make(chan os.Signal, 1)
	changes := make(chan struct{}, 1)
	done := make(chan struct{})
	signal.Notify(sig, syscall.SIGWINCH)
	go func() {
		for {
			select {
			case <-sig:
				select {
				case changes <- struct{}{}:
				default:
				}
			case <-done:
				return
			}
		}
	}()
	return changes, func() {
		signal.Stop(sig)
		close(done)
	}
}
