package cli

import (
	"context"
	"syscall"
	"testing"
	"time"
)

// A signal ends the context with itself as the cause, and stop ends it with none.
func TestUntilSignalEndsWithTheSignalAsItsCause(t *testing.T) {
	ctx, stop := UntilSignal(context.Background())
	defer stop()
	if _, ok := SignalCause(ctx); ok {
		t.Fatal("a signal before any is the cause")
	}
	if err := syscall.Kill(syscall.Getpid(), syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	select {
	case <-ctx.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("SIGTERM did not end the context")
	}
	if cut, ok := SignalCause(ctx); !ok || cut.Sig != syscall.SIGTERM {
		t.Errorf("cause = %v, %v, want SIGTERM", cut, ok)
	}
	ctx2, stop2 := UntilSignal(context.Background())
	stop2()
	if _, ok := SignalCause(ctx2); ok {
		t.Error("stop left a signal as the cause")
	}
}
