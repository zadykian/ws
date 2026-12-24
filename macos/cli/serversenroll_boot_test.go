package cli

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// ssh's exit 255 may mean no card plugged in, a host not up yet or a root that lacks the card's key.
// The error names the way on from each, and does so for an ssh that never ran too.
func TestEnrollWaitsForTheFirstBoot(t *testing.T) { //nolint:paralleltest // it sets macAge, which other tests read
	byConsole := "plug a card in, enroll again once it answers, else read /var/log/cloud-init-output.log, " +
		"and root's authorized_keys for the card's key, at its console"
	for _, c := range []struct {
		err  error
		ok   bool
		want string
	}{
		{effecttest.ExitError(2), true, "the first boot of lab ended with warnings: read /var/log/cloud-init-output.log there"},
		{effecttest.ExitError(127), true, ""},
		{effecttest.ExitError(1), false, "the first boot of lab failed: read /var/log/cloud-init-output.log there, " +
			"then run ws ubuntu host setup, reboot it and enroll again"},
		{effecttest.ExitError(255), false, "cannot log in to lab: exit status 255: " + byConsole},
		{errors.New("ssh: not found"), false, "cannot log in to lab: ssh: not found: " + byConsole},
	} {
		p, mac, _, _ := enrollFixture(t, nil)
		mac.Results[bootLine] = effecttest.Result{Err: c.err}
		status, _, stderr := enrollWs(p, "")
		if (status == 0) != c.ok || !strings.Contains(stderr, c.want) || (callAt(mac.Calls, sealLine) >= 0) != c.ok {
			t.Errorf("cloud-init's %v: status = %d, stderr = %q; want %q", c.err, status, stderr, c.want)
		}
	}
}

// cancelAt cancels the run's context where line runs, as a Ctrl-C does, and gives ssh's exit 255.
type cancelAt struct {
	effect.Machine
	line   string
	cancel context.CancelFunc
}

func (m cancelAt) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	if strings.Join(append([]string{name}, args...), " ") == m.line {
		m.cancel()
		return nil, effecttest.ExitError(255)
	}
	return m.Machine.Run(ctx, name, args...)
}

// A Ctrl-C ends enroll's wait alone: the first boot goes on, and no ssh failed.
func TestEnrollStopsWaitingForTheFirstBoot(t *testing.T) { //nolint:paralleltest // it sets macAge, which other tests read
	p, mac, _, _ := enrollFixture(t, nil)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	p.Machine = cancelAt{Machine: mac, line: bootLine, cancel: cancel}
	var stderr strings.Builder
	status := enginecli.Execute(ctx, enginecli.Root(p, Command(p)), []string{"macos", "servers", "enroll", "--server", "lab"},
		strings.NewReader(""), io.Discard, &stderr)
	want := "enroll stopped waiting for the first boot of lab, which goes on there: enroll again once it ends"
	if status == 0 || !strings.Contains(stderr.String(), want) || callAt(mac.Calls, sealLine) >= 0 {
		t.Errorf("status = %d, stderr = %q; want %q", status, stderr.String(), want)
	}
}
