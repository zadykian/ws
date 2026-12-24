package cli

import (
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/internal/loginkeys"
)

// The doctor's agent passes by any one card of WS_KEYS. It starts no agent, as a dead one is a fault
// to report, and signs nothing, as a signature may ask for a touch.
func TestSSHCardNamesTheCardThatTheAgentLists(t *testing.T) {
	t.Parallel()
	const spare = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIAABAgMEBQYHCAkKCwwNDg8QERITFBUWFxgZGhscHR4f"
	two := "[{name: nano, key: " + loginkeys.Default()[0].Line + ", card: true}, {name: spare, key: " + spare + ", card: true}]"
	for _, c := range []struct {
		name, keys     string
		listed         effecttest.Result
		status         int
		stdout, stderr string
	}{
		{"ws's own card", "", effecttest.Result{Out: []byte(loginkeys.Default()[0].Line + " cardno:1\n")}, 0, "yubikey-5c-nano\n", ""},
		{"the second card alone", two, effecttest.Result{Out: []byte(spare + " cardno:2\n")}, 0, "spare\n", ""},
		{"no card", two, effecttest.Result{Out: []byte("The agent has no identities.\n"), Err: effecttest.ExitError(1)}, 1, "", "nano, spare"},
		{"no agent", "", effecttest.Result{Err: effecttest.ExitError(2)}, 1, "", "gpgconf --launch gpg-agent"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			m := effecttest.NewMachine()
			m.Results[listLine] = c.listed
			p := withEnv(fakeProcess(), map[string]string{"HOME": "/h", "WS_KEYS": c.keys})
			p.Machine = m
			status, stdout, stderr := runWs(p, "macos", "ssh", "card")
			if status != c.status || stdout != c.stdout || !strings.Contains(stderr, c.stderr) {
				t.Errorf("status = %d, stdout = %q, stderr = %q; want %d, %q, %q", status, stdout, stderr, c.status, c.stdout, c.stderr)
			}
			if len(m.Calls) != 1 {
				t.Errorf("calls = %q, want the one list", m.Calls)
			}
		})
	}
}
