package cli

import (
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

const strayLine = "By hand: the secrets hold " + olderKey + " under ws-a, a key of no host in known_hosts"

// inOrder fails the test where text lacks a part, or holds it before the part that precedes it.
func inOrder(t *testing.T, text string, parts ...string) {
	t.Helper()
	at := 0
	for _, part := range parts {
		i := strings.Index(text[at:], part)
		if i < 0 {
			t.Errorf("%q lacks %q after its byte %d", text, part, at)
			return
		}
		at += i + len(part)
	}
}

// A signing key that GitHub refuses fails enroll, and the Mac's bootstrap runs all the same.
func TestEnrollRunsTheMacsBootstrapAfterAFailedUpload(t *testing.T) { //nolint:paralleltest // it sets macAge, which other tests read
	p, mac, _, _ := enrollFixture(t, nil)
	signingGuests(mac)
	mac.Results[devPost] = effecttest.Result{Err: effecttest.ExitError(1)}
	status, stdout, stderr := enrollWs(p, "")
	if status != 1 || !strings.Contains(stderr, "signing key") || strings.Contains(stdout, "bootstrap failed") {
		t.Errorf("status = %d, stdout = %q, stderr = %q; want 1 by the signing key alone", status, stdout, stderr)
	}
	if callAt(mac.Calls, macBootstrapCall) <= callAt(mac.Calls, devPost) {
		t.Errorf("calls %q: want the Mac's bootstrap after the upload", mac.Calls)
	}
}

// The Mac's bootstrap may fail at a sudo that nobody answers. The host is enrolled all the same, so
// enroll exits 0, and its last line gives the way on.
func TestEnrollKeepsTheHostsExitWhereTheMacsBootstrapFails(t *testing.T) { //nolint:paralleltest // it sets macAge, which other tests read
	p, mac, _, _ := enrollFixture(t, heldBy(olderKey))
	mac.Results[strings.TrimPrefix(macBootstrapCall, "run ")] = effecttest.Result{Err: effecttest.ExitError(1)}
	status, stdout, stderr := enrollWs(p, "")
	if status != 0 {
		t.Errorf("status = %d, stderr = %q; want the host's 0", status, stderr)
	}
	failed := "the Mac's bootstrap failed: mise -C /opt/ws/macos bootstrap: exit status 1: run ws macos setup, which finishes it\n"
	inOrder(t, stdout, strayLine, failed)
	if !strings.HasSuffix(stdout, failed) {
		t.Errorf("stdout = %q, want %q last", stdout, failed)
	}
}
