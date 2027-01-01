package cli

import (
	"bytes"
	"context"
	"io"
	"strings"
	"syscall"
	"testing"
	"time"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// stops are the signals that end a run of enroll or remove as a failure does.
var stops = []syscall.Signal{syscall.SIGINT, syscall.SIGTERM}

// pending is what gh prints of checks that still run, so that the landing waits.
const pending = `[{"name":"values","bucket":"pending"}]`

func TestEnrollRemovesTheCloneOnASignal(t *testing.T) { //nolint:paralleltest // it sets macAge, which other tests read
	for _, sig := range stops {
		p, mac, _, _ := enrollFixture(t)
		p.Machine = &signaled{Mac: mac, sig: sig, at: keysLine + ` --jq .[] | [.id, .title, .key, .read_only] | @tsv`}
		status, _, stderr := enrollWs(p, "")
		if status != 1 || callAt(mac.Calls, sealLine) >= 0 {
			t.Errorf("enroll on %v: status = %d, stderr = %q, calls %q; want 1 and no key sent", sig, status, stderr, mac.Calls)
		}
		if calls := mac.Calls; calls[len(calls)-1] != "run rm -rf "+mac.Base {
			t.Errorf("enroll on %v leaves the clone: %q", sig, calls)
		}
	}
}

func TestRemoveRemovesTheCloneOnASignal(t *testing.T) { //nolint:paralleltest // it sets macAge, which other tests read
	for _, sig := range stops {
		p, mac, _ := removeSecretsFixture(t, heldBy(labRecipient))
		mac.Results[checksLine] = effecttest.Result{Out: []byte(pending)}
		p.Machine = &signaled{Mac: mac, sig: sig, at: checksLine}
		status, _, stderr := runWs(p, "macos", "servers", "remove", "lab")
		if status != 1 || !strings.Contains(stderr, "stopped waiting for the checks") ||
			!strings.Contains(stderr, "lab stays on the Mac") {
			t.Errorf("remove on %v: status = %d, stderr = %q", sig, status, stderr)
		}
		calls := mac.Calls
		if calls[len(calls)-1] != "run rm -rf "+mac.Base || callAt(calls, "ssh-keygen -R") >= 0 {
			t.Errorf("remove on %v leaves the clone, or forgets the host: %q", sig, calls)
		}
	}
}

// A signal at the question on the scanned key ends enroll, which would otherwise wait for an answer
// that never comes.
func TestEnrollStopsAtTheFingerprintOnASignal(t *testing.T) { //nolint:paralleltest // it sets macAge, which other tests read
	for _, sig := range stops {
		p, mac, _, _ := enrollFixture(t)
		scannable(mac)
		p.Machine = &signaled{Mac: mac, sig: sig, at: "ssh-keyscan -t ed25519 -p 22022 192.0.2.7"}
		// A terminal where nobody answers.
		in, w := io.Pipe()
		var out, errs bytes.Buffer
		done := make(chan int, 1)
		go func() {
			done <- enginecli.Execute(context.Background(), enginecli.Root(p, Command(p)),
				[]string{"macos", "servers", "enroll", "--server", "lab"}, in, &out, &errs)
		}()
		select {
		case status := <-done:
			if status != 1 || !strings.Contains(errs.String(), "no answer on the host key of lab") {
				t.Errorf("enroll on %v: status = %d, stderr = %q", sig, status, errs.String())
			}
		case <-time.After(10 * time.Second):
			t.Fatalf("enroll on %v still waits for the answer", sig)
		}
		_ = w.Close()
		if _, ok := mac.Machine.Files[knownHosts]; ok || cloned(mac.Calls) {
			t.Errorf("enroll on %v recorded the key, or cloned the secrets: %q", sig, mac.Calls)
		}
	}
}
