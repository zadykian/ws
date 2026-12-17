package gpu

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestCommandStreamsTheLinesOfTheChild(t *testing.T) {
	t.Parallel()
	g := &GPUs{Retry: time.Hour}
	ctx, stop := context.WithCancel(t.Context())
	done := make(chan struct{})
	// By exec the sleep is the child itself. A shell that forks it would leave it behind at the kill,
	// and it would hold the stream open for its 60 s.
	go func() { g.Run(ctx, command("sh", "-c", "echo 0, 45; echo 1, 50; exec sleep 60")); close(done) }()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if v, err := g.Temperature(1); err == nil {
			if v != 50 {
				t.Fatalf("GPU 1 = %v, want 50", v)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("no reading of GPU 1")
		}
		time.Sleep(time.Millisecond)
	}
	stop()
	<-done
}

func TestCommandWithoutTheProgramIsAStartError(t *testing.T) {
	t.Parallel()
	_, err := command("ws-no-such-program")(t.Context())
	if err == nil || !strings.Contains(err.Error(), "ws-no-such-program") {
		t.Errorf("start = %v, want an error naming the program", err)
	}
}
