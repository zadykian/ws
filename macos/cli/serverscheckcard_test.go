package cli

import (
	"context"
	"errors"
	"io"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/internal/loginkeys"
	"github.com/zadykian/ws/internal/tailnet"
)

// The command lines of the card's signature, on ws's own list of keys. gpg's agent starts, lists its
// keys and signs by the one that the .pub names.
const (
	launchLine = "/opt/homebrew/bin/gpgconf --launch gpg-agent"
	listLine   = "env SSH_AUTH_SOCK=/h/.gnupg/S.gpg-agent.ssh ssh-add -L"
	signLine   = "env SSH_AUTH_SOCK=/h/.gnupg/S.gpg-agent.ssh ssh-add -T /h/.ssh/yubikey-5c-nano.pub"
	// cardAsks is what the person reads as the card signs.
	cardAsks = "ws servers: yubikey-5c-nano signs: type its PIN where asked, and touch it where its light blinks\n"
)

// cardSigns has ws's own card plugged in, and sign.
func cardSigns(m *effecttest.Machine) {
	m.Results[launchLine], m.Results[signLine] = effecttest.Result{}, effecttest.Result{}
	m.Results[listLine] = effecttest.Result{Out: []byte("ssh-ed25519 AAAAother x\n" + loginkeys.Default()[0].Line + " cardno:1\n")}
}

// With no card to sign, each login would wait on it. So the check says so once and tries none. A
// server that needs no login to fail still gets its line.
func TestServersCheckTriesNoLoginWithoutTheCardsSignature(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, line string
		result     effecttest.Result
		want       string
	}{
		{"a dead agent", launchLine, effecttest.Result{Err: &exec.ExitError{Stderr: []byte("gpg-agent.conf:2: bad option\n")}},
			"fail gpg's agent: gpg-agent.conf:2: bad option\n"},
		{"no card", listLine, effecttest.Result{Out: []byte("The agent has no identities.\n"), Err: effecttest.ExitError(1)},
			"fail card: gpg's agent lists no key of yubikey-5c-nano: plug in one of WS_KEYS's cards\n"},
		{"a wrong PIN", signLine, effecttest.Result{Err: &exec.ExitError{Stderr: []byte("Agent signature failed: agent refused operation\n")}},
			"fail card yubikey-5c-nano: Agent signature failed: agent refused operation\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			var m *effecttest.Machine
			status, stdout, _ := serversCheck(t, func(fake *effecttest.Machine) {
				m = fake
				m.Results[c.line] = c.result
				m.Results[tailnetLine] = effecttest.Result{Out: nodesOf(tailnet.Peer{HostName: "srv", Online: true})}
			})
			want := c.want + "fail host.lab by the tailnet: the Tailscale app lists no node of lab\n"
			if status != 1 || stdout != want {
				t.Errorf("status = %d, stdout = %q; want 1, %q", status, stdout, want)
			}
			if slices.ContainsFunc(m.Calls, func(call string) bool { return strings.HasPrefix(call, "run ssh ") }) {
				t.Errorf("a login ran without the card, in %q", m.Calls)
			}
		})
	}
}

// Servers that get no login need no card.
func TestServersCheckAsksNoSignatureForNoLogin(t *testing.T) {
	t.Parallel()
	var m *effecttest.Machine
	_, _, stderr := serversCheck(t, func(fake *effecttest.Machine) {
		m = fake
		m.Results[findSrv], m.Results[findLab] = effecttest.Result{Err: effecttest.ExitError(1)}, effecttest.Result{Err: effecttest.ExitError(1)}
	})
	if stderr != "" || slices.Contains(m.Calls, "run "+launchLine) {
		t.Errorf("stderr = %q, calls %q; want no word of the card and no start of the agent", stderr, m.Calls)
	}
}

// hungStep leaves the command line that it names hanging until its context ends, which kills it.
type hungStep struct {
	*effecttest.Machine
	line string
}

func (m hungStep) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	if strings.Join(append([]string{name}, args...), " ") == m.line {
		<-ctx.Done()
		return nil, errors.New("signal: killed")
	}
	return m.Machine.Run(ctx, name, args...)
}

func TestSignOnceNamesTheStepThatOutlastsItsWait(t *testing.T) {
	t.Parallel()
	for line, want := range map[string]string{
		launchLine: "fail gpg's agent: no start within 10ms",
		listLine:   "fail card: no answer of gpg's agent within 10ms",
		signLine:   "fail card yubikey-5c-nano: no signature within 10ms",
	} {
		m := effecttest.NewMachine()
		cardSigns(m)
		got := signOnce(t.Context(), hungStep{m, line}, "/h", loginkeys.Default()[:1], io.Discard, 10*time.Millisecond)
		if got != want {
			t.Errorf("signOnce with %s hung = %q, want %q", line, got, want)
		}
	}
}
