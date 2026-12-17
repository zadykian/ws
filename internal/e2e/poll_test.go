package e2e

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestPoll(t *testing.T) {
	t.Parallel()
	t.Run("a waits gives a slow probe its whole bound", func(t *testing.T) {
		t.Parallel()
		slow := func(context.Context) error {
			time.Sleep(300 * time.Millisecond)
			return errors.New("not yet")
		}
		start := time.Now()
		err := Poll(t.Context(), 2*time.Second, Step, slow)
		if took := time.Since(start); took < 2*time.Second {
			t.Errorf("it gave up after %s", took)
		}
		if !errors.Is(err, ErrBound) {
			t.Errorf("got %v, want ErrBound", err)
		}
		if want := "hit its bound of 2s, and the probe's last error: not yet"; err == nil || err.Error() != want {
			t.Errorf("got %v, want %q", err, want)
		}
	})
	t.Run("a poll ends where its probe passes", func(t *testing.T) {
		t.Parallel()
		tries := 0
		probe := func(context.Context) error {
			tries++
			if tries < 3 {
				return errors.New("not yet")
			}
			return nil
		}
		if err := Poll(t.Context(), time.Minute, time.Millisecond, probe); err != nil || tries != 3 {
			t.Errorf("got %v after %d tries, want nil after 3", err, tries)
		}
	})
}
