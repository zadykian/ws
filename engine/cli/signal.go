package cli

import (
	"context"
	"errors"
	"os"
	"os/signal"
	"syscall"

	"github.com/zadykian/ws/engine"
)

// UntilSignal returns a context that SIGHUP, SIGINT or SIGTERM ends, with the signal as its cause,
// and the func that stops listening and frees the context.
func UntilSignal(parent context.Context) (context.Context, func()) {
	ctx, cancel := context.WithCancelCause(parent)
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGHUP, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		select {
		case s := <-signals:
			cancel(engine.SignalExit{Sig: s.(syscall.Signal)}) //nolint:forcetypeassert // Notify's signals are syscall.Signal
		case <-ctx.Done():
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
