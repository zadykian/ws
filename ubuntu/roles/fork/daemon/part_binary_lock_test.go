package daemon

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// meeting is a machine whose push into a-1 waits up to 3 s for a second one, and fails the test
// where one comes, as both write one file.
type meeting struct {
	*copying
	t    *testing.T
	push chan struct{}
}

func (m *meeting) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	if strings.Join(append([]string{name}, args...), " ") == pushLine {
		select {
		case m.push <- struct{}{}:
			m.t.Error("two pushes write a-1/usr/local/bin/ws.ws-new at once")
		case <-m.push:
		case <-time.After(3 * time.Second):
		}
	}
	return m.copying.Run(ctx, name, args...)
}

// A start that Incus made alone and a reload push into the fork in turn, though the start holds no
// lock of the fork. The second finds the host's sum and pushes nothing.
func TestOutsideStartAndReloadPushOnce(t *testing.T) {
	t.Parallel()
	svc, m, _ := binaryHost(t, effecttest.Result{Out: []byte("bbb  /usr/local/bin/ws\n")})
	m.After = map[string]map[string]effecttest.Result{moveLine: {forkSumLine: {Out: []byte("aaa  /usr/local/bin/ws\n")}}}
	svc.M = &meeting{copying: m, t: t, push: make(chan struct{})}
	var wg sync.WaitGroup
	wg.Go(func() { svc.event(t.Context(), eventLine("instance-started", "a-1")) })
	wg.Go(func() { svc.reconcileParts(t.Context()) })
	wg.Wait()
	sums, pushes := 0, 0
	for _, c := range m.Calls {
		switch c {
		case "stream " + forkSumLine:
			sums++
		case "run " + pushLine:
			pushes++
		}
	}
	if sums != 2 || pushes != 1 {
		t.Errorf("read a-1's sum %d times and pushed %d times, want 2 and 1: calls = %q", sums, pushes, m.Calls)
	}
}
