package cli

import (
	"os"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/internal/tailnet"
)

// labOff is the list of a host whose bot, reviewer and VPN lack a value, the alerts' two inputs
// apart in it.
const labOff = "WS_TELEGRAM_TOKEN\tthe alerts\nWS_REVIEW_CLAUDE_TOKEN\tthe reviewer\nWS_TELEGRAM_CHAT\tthe alerts\nWS_VPN_SSWAN\tthe VPN\n"

// Each part has one line, with its inputs, between the lines by hand and ssh's. None changes the exit.
func TestEnrollNamesEachPartThatStaysOff(t *testing.T) { //nolint:paralleltest // it sets macAge, which other tests read
	p, mac, _, _ := enrollFixture(t, heldBy(olderKey))
	mac.Results[emptyLine] = effecttest.Result{Out: []byte(labOff)}
	p.Machine = bootstrapping{mac}
	status, stdout, stderr := enrollWs(p, "")
	if status != 0 {
		t.Errorf("status = %d, stderr = %q; want 0", status, stderr)
	}
	inOrder(t, stdout, strayLine,
		"\noff on lab: the alerts, as the secrets hold no value of WS_TELEGRAM_TOKEN, WS_TELEGRAM_CHAT\n",
		"off on lab: the reviewer, as the secrets hold no value of WS_REVIEW_CLAUDE_TOKEN\n",
		"off on lab: the VPN, as the secrets hold no value of WS_VPN_SSWAN\n", tailnetFirst)
	if n := strings.Count(stdout, "off on lab: "); n != 3 {
		t.Errorf("stdout = %q: %d lines of parts, want 3", stdout, n)
	}
}

func TestEnrollNamesNoPartWhereEachInputHasAValue(t *testing.T) { //nolint:paralleltest // it sets macAge, which other tests read
	p, _, _, _ := enrollFixture(t, nil)
	if status, stdout, stderr := enrollWs(p, ""); status != 0 || strings.Contains(stdout, "off on lab") {
		t.Errorf("status = %d, stdout = %q, stderr = %q; want 0 and no part", status, stdout, stderr)
	}
}

// The host outside the tailnet fails enroll, which still runs the Mac's bootstrap and prints the other
// parts. The error names the value's page.
func TestEnrollFailsWithNoTailnetKey(t *testing.T) { //nolint:paralleltest // it sets macAge, which other tests read
	p, mac, _, _ := enrollFixture(t, nil)
	mac.Results[emptyLine] = effecttest.Result{Out: []byte(tailnet.AuthKeyVar + "\tthe tailnet\n" + labOff)}
	status, stdout, stderr := enrollWs(p, "")
	want := "WS_TAILSCALE_AUTHKEY is empty in the secrets, so the run joined lab to no tailnet: " +
		"set it by ubuntu/runbook.md#the-tailnet, then enroll again\n"
	if status != 1 || !strings.HasSuffix(stderr, want) {
		t.Errorf("status = %d, stderr = %q; want 1 and %q last", status, stderr, want)
	}
	if strings.Contains(stdout, "off on lab: the tailnet") || !strings.Contains(stdout, "off on lab: the VPN") {
		t.Errorf("stdout = %q, want the other parts alone", stdout)
	}
	if callAt(mac.Calls, macBootstrapCall) < 0 {
		t.Errorf("calls %q: want the Mac's bootstrap all the same", mac.Calls)
	}
}

// A failed upload of a signing key hides no empty tailnet key.
func TestEnrollReportsTheUploadAndTheTailnetKey(t *testing.T) { //nolint:paralleltest // it sets macAge, which other tests read
	p, mac, _, _ := enrollFixture(t, nil)
	signingGuests(mac)
	mac.Results[devPost] = effecttest.Result{Err: effecttest.ExitError(1)}
	mac.Results[emptyLine] = effecttest.Result{Out: []byte(tailnet.AuthKeyVar + "\tthe tailnet\n")}
	status, _, stderr := enrollWs(p, "")
	if status != 1 {
		t.Errorf("status = %d, want 1", status)
	}
	inOrder(t, stderr, "signing key", "WS_TAILSCALE_AUTHKEY is empty")
}

// A list that does not read may hold the tailnet's key, so enroll fails. A second enroll writes no
// missing list where the secrets' commit has not moved, so that error names the host's setup.
func TestEnrollFailsWhereTheListDoesNotRead(t *testing.T) { //nolint:paralleltest // it sets macAge, which other tests read
	for exit, want := range map[int]string{
		1: "lab holds no /var/lib/ws/secrets-key/empty-inputs: run ws ubuntu host setup there first\n",
		255: "cannot read /var/lib/ws/secrets-key/empty-inputs of lab by ssh: exit status 255: " +
			"run the command again once the host answers\n",
	} {
		p, mac, _, _ := enrollFixture(t, nil)
		mac.Results[emptyLine] = effecttest.Result{Err: effecttest.ExitError(exit)}
		if status, _, stderr := enrollWs(p, ""); status != 1 || !strings.HasSuffix(stderr, want) {
			t.Errorf("cat's exit %d: status = %d, stderr = %q; want 1 and %q last", exit, status, stderr, want)
		}
	}
}

// A failed run of the host wrote no list, so enroll reads none.
func TestEnrollReadsNoListAfterAFailedRun(t *testing.T) { //nolint:paralleltest // it sets macAge, which other tests read
	p, mac, _, _ := enrollFixture(t, nil)
	mac.Results[followRun] = effecttest.Result{Err: effecttest.ExitError(1)}
	if status, _, _ := enrollWs(p, ""); status != 1 || callAt(mac.Calls, emptyLine) >= 0 {
		t.Errorf("status = %d, calls %q; want 1 and no read of the list", status, mac.Calls)
	}
}

// The task writes the file that enroll reads.
func TestTheHostsTaskWritesTheListThatEnrollReads(t *testing.T) {
	t.Parallel()
	task, err := os.ReadFile("../../ubuntu/host/mise-tasks/secrets")
	if err != nil {
		t.Fatal(err)
	}
	if want := " empty=$root" + emptyInputs + "\n"; !strings.Contains(string(task), want) {
		t.Errorf("the host's secrets task holds no %q", want)
	}
}
