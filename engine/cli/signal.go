package cli

import (
	"context"
	"errors"
	"os"
	"os/signal"
	"sync/atomic"
	"syscall"

	"github.com/zadykian/ws/engine"
)

// UntilSignal returns a context that SIGHUP, SIGINT or SIGTERM ends, with the signal as its cause,
// and the func that stops listening and frees the context.
func UntilSignal(parent context.Context) (context.Context, func()) {
	return until(parent, func(syscall.Signal) bool { return true }, syscall.SIGHUP, syscall.SIGINT, syscall.SIGTERM)
}

// UntilSignalInGroup is UntilSignal, SIGQUIT too, for a run whose command shares ws's process
// group. Once running is called, SIGTERM alone ends the context. A terminal sends HUP, INT and QUIT
// to the whole group, so the command has them already, and a TERM on top would cut its cleanup.
func UntilSignalInGroup(parent context.Context) (ctx context.Context, running, stop func()) {
	var runs atomic.Bool
	ctx, stop = until(parent, func(s syscall.Signal) bool { return s == syscall.SIGTERM || !runs.Load() },
		syscall.SIGHUP, syscall.SIGINT, syscall.SIGQUIT, syscall.SIGTERM)
	return ctx, func() { runs.Store(true) }, stop
}

// until returns a context that the first of sigs that ends accepts ends, and the func that stops
// listening and frees it. The signals that ends refuses are dropped.
func until(parent context.Context, ends func(syscall.Signal) bool, sigs ...os.Signal) (context.Context, func()) {
	ctx, cancel := context.WithCancelCause(parent)
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, sigs...)
	go func() {
		for {
			select {
			case s := <-signals:
				if sig := s.(syscall.Signal); ends(sig) { //nolint:forcetypeassert // Notify's signals are syscall.Signal
					cancel(engine.SignalExit{Sig: sig})
					return
				}
			case <-ctx.Done():
				return
			}
		}
	}()
	return ctx, func() {
		signal.Stop(signals)
		cancel(nil)
	}
}

// SignalCause returns the signal that ended ctx by UntilSignal, if one did.
func SignalCause(ctx context.Context) (engine.SignalExit, bool) {
	var cut engine.SignalExit
	return cut, errors.As(context.Cause(ctx), &cut)
}
