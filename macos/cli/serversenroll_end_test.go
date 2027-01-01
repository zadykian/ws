package cli

import (
	"context"
	"net/netip"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/internal/setup"
	"github.com/zadykian/ws/internal/sshcfg"
	"github.com/zadykian/ws/internal/tailnet"
	"github.com/zadykian/ws/macos/roles/secrets/secretstest"
	"github.com/zadykian/ws/macos/values"
)

// offList is a run's list of one input left empty, and offLine the line that enroll prints of it.
const (
	offList = "WS_TELEGRAM_TOKEN\tthe Telegram bot\n"
	offLine = "off on lab: the Telegram bot, as the secrets hold no value of WS_TELEGRAM_TOKEN\n"
)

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

// labAt is ssh's config where the Mac's last bootstrap read lab's node at addr.
func labAt(addr string) string {
	return sshcfg.Config(sshcfg.Inputs{Hosts: []sshcfg.Host{
		{Name: "lab", Tailnet: netip.MustParseAddr(addr), Fallback: "203.0.113.7", Port: 22001}}})
}

// labOnTailnet is ssh's config once the bootstrap has read the node that nodesOf lists.
var labOnTailnet = labAt("100.64.0.7")

// bootstrapping writes ssh's config, and has the app list lab, where the Mac's bootstrap runs: a
// read before it finds neither.
type bootstrapping struct{ *secretstest.Mac }

func (m bootstrapping) Pass(ctx context.Context, root bool, name string, args ...string) error {
	if name == setup.MisePath {
		m.Machine.Files[sshcfg.File] = []byte(labOnTailnet)
		m.Results[tailnetLine] = effecttest.Result{Out: nodesOf(tailnet.Peer{HostName: "lab"})}
	}
	return m.Mac.Pass(ctx, root, name, args...)
}

const tailnetFirst = "ssh host.lab tries the tailnet first, then the public path\n"

// ssh's line is read after the bootstrap, and comes after the parts that stay off.
func TestEnrollEndsInTheLinesInOrder(t *testing.T) { //nolint:paralleltest // it sets macAge, which other tests read
	p, mac, _, _ := enrollFixture(t, nil)
	signingGuests(mac)
	mac.Results[emptyLine] = effecttest.Result{Out: []byte(offList)}
	p.Machine = bootstrapping{mac}
	status, stdout, stderr := enrollWs(p, "")
	if status != 0 {
		t.Errorf("status = %d, stderr = %q; want 0", status, stderr)
	}
	inOrder(t, stdout, "added the signing key dev@lab\n", offLine, tailnetFirst)
	if !strings.HasSuffix(stdout, tailnetFirst) {
		t.Errorf("stdout = %q, want %q last", stdout, tailnetFirst)
	}
}

// The line says what the Mac knows, by ssh's config and the app's list: the host itself may be on the
// tailnet while the app is off. A reinstalled host has a new address, and the config keeps the old
// one until a bootstrap passes.
func TestSSHPathSaysWhatTheMacKnows(t *testing.T) {
	t.Parallel()
	listed := effecttest.Result{Out: nodesOf(tailnet.Peer{HostName: "lab"})}
	lacks := "ssh host.lab has the public path alone, as ssh's config lacks the host's address on the tailnet: " +
		"run ws macos setup, which writes it"
	noNode := "the Mac's tailnet lists no node lab, so ssh host.lab has the public path alone: run ws macos setup once " +
		"Tailscale's app on the Mac lists it"
	for _, c := range []struct {
		name, config string
		status       effecttest.Result
		want         string
	}{
		{"an address in ssh's config", labOnTailnet, listed, strings.TrimSpace(tailnetFirst)},
		{"a node that ssh's config lacks, after a failed bootstrap", "", listed, lacks},
		{"the old node's address in ssh's config", labAt("100.64.0.99"), listed, lacks},
		{"an address in ssh's config, and the app off", labOnTailnet, effecttest.Result{Err: effecttest.ExitError(1)},
			strings.TrimSpace(tailnetFirst)},
		{"another node alone", "", effecttest.Result{Out: nodesOf(tailnet.Peer{HostName: "srv"})}, noNode},
		{"the app off", "", effecttest.Result{Err: effecttest.ExitError(1)}, noNode},
	} {
		m := effecttest.NewMachine()
		m.Files[sshcfg.File] = []byte(c.config)
		m.Results[tailnetLine] = c.status
		if got := sshPath(t.Context(), m, "lab"); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

// ending runs no command under a context that ended, as the real machine does.
type ending struct{ effect.Machine }

func (m ending) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return m.Machine.Run(ctx, name, args...)
}

// A Ctrl-C at the bootstrap's sudo ends enroll's context, and the app still lists lab.
func TestSSHPathReadsTheTailnetAfterACtrlC(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Results[tailnetLine] = effecttest.Result{Out: nodesOf(tailnet.Peer{HostName: "lab"})}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if got := sshPath(ctx, ending{m}, "lab"); !strings.Contains(got, "ssh's config lacks") {
		t.Errorf("%q, want lab's node read all the same", got)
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
	p, mac, _, _ := enrollFixture(t, nil)
	mac.Results[emptyLine] = effecttest.Result{Out: []byte(offList)}
	mac.Results[strings.TrimPrefix(macBootstrapCall, "run ")] = effecttest.Result{Err: effecttest.ExitError(1)}
	status, stdout, stderr := enrollWs(p, "")
	if status != 0 {
		t.Errorf("status = %d, stderr = %q; want the host's 0", status, stderr)
	}
	failed := "the Mac's bootstrap failed: mise -C /opt/ws/macos bootstrap: exit status 1: run ws macos setup, which finishes it\n"
	inOrder(t, stdout, offLine, "ssh host.lab has the public path alone", failed)
	if !strings.HasSuffix(stdout, failed) {
		t.Errorf("stdout = %q, want %q last", stdout, failed)
	}
}

// enroll reads its own server's file alone, so another's bad value shows first at the Mac's
// bootstrap. mise does not run then, as it might write files before a unit reads a value.
func TestEnrollRunsNoBootstrapOverABadValue(t *testing.T) { //nolint:paralleltest // it sets macAge, which other tests read
	p, mac, _, _ := enrollFixture(t, heldBy(olderKey))
	writeWsValues(mac.Machine, values.Text("WS_SLOT", "999"))
	status, stdout, stderr := enrollWs(p, "")
	if status != 0 {
		t.Errorf("status = %d, stderr = %q; want the host's 0", status, stderr)
	}
	inOrder(t, stdout, "the Mac's bootstrap failed: server srv: ", "servers/srv/values.yml, line 1: WS_SLOT=999 is not a number",
		"run ws macos setup, which finishes it\n")
	if callAt(mac.Calls, macBootstrapCall) >= 0 {
		t.Errorf("calls %q: want no bootstrap over a bad value", mac.Calls)
	}
}
