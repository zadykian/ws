package cli

import (
	"context"
	"syscall"
	"testing"
	"time"

	"github.com/zadykian/ws/engine"
)

// A signal ends the context with itself as the cause, and stop ends it with none.
func TestUntilSignalEndsWithTheSignalAsItsCause(t *testing.T) { //nolint:paralleltest // it sends a signal to its own process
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

// Before running, QUIT ends the wait as INT does. After it, INT is the command's and is dropped,
// and TERM ends the context.
func TestUntilSignalInGroupLeavesTheGroupsSignalsOnceRunning(t *testing.T) { //nolint:paralleltest // it sends a signal to its own process
	ctx, _, stop := UntilSignalInGroup(context.Background())
	defer stop()
	if err := syscall.Kill(syscall.Getpid(), syscall.SIGQUIT); err != nil {
		t.Fatal(err)
	}
	if cut, ok := waitCause(ctx, time.Second); !ok || cut.Sig != syscall.SIGQUIT {
		t.Errorf("cause before running = %v, %v, want SIGQUIT", cut, ok)
	}
	ctx2, running, stop2 := UntilSignalInGroup(context.Background())
	defer stop2()
	running()
	if err := syscall.Kill(syscall.Getpid(), syscall.SIGINT); err != nil {
		t.Fatal(err)
	}
	if cut, ok := waitCause(ctx2, 200*time.Millisecond); ok {
		t.Errorf("%v ended the context while the command runs", cut)
	}
	if err := syscall.Kill(syscall.Getpid(), syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	if cut, ok := waitCause(ctx2, 5*time.Second); !ok || cut.Sig != syscall.SIGTERM {
		t.Errorf("cause while running = %v, %v, want SIGTERM", cut, ok)
	}
}

// waitCause waits up to d for ctx to end, and returns its signal.
func waitCause(ctx context.Context, d time.Duration) (engine.SignalExit, bool) {
	select {
	case <-ctx.Done():
	case <-time.After(d):
	}
	return SignalCause(ctx)
}
