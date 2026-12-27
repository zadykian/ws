package cli

import (
	"os/exec"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/cli/clitest"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/internal/agekey"
	"github.com/zadykian/ws/internal/setup"
	"github.com/zadykian/ws/internal/setup/setuptest"
)

const (
	hostBootstrapLine = "/usr/local/bin/mise -C /opt/ws/ubuntu/host bootstrap"
	hostTaskLine      = "/usr/local/bin/mise -C /opt/ws/ubuntu/host run secrets"
	// hostRecipient is a made-up recipient in the secrets key's form.
	hostRecipient = "age1qqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqq"
)

// hostProcess is setupProcess for the host: the machine's bootstrap runs in ubuntu/host, and leaves
// the secrets key's recipient and the task's inputs. No fork service runs, and no Incus stands.
func hostProcess(rel setup.MiseRelease) (enginecli.Env, *effecttest.Machine) {
	p, m := setupProcess(rel)
	delete(m.Results, bootstrapLine)
	m.Results[hostBootstrapLine], m.Results[hostTaskLine] = effecttest.Result{}, effecttest.Result{}
	m.Files[agekey.SecretsKeyPub] = []byte(hostRecipient + "\n")
	for _, input := range taskInputs {
		m.Files[input] = []byte("made by the plain bootstrap")
	}
	m.Results[forksPID] = effecttest.Result{Out: []byte("0\n")}
	m.Results["incus list --format json"] = effecttest.Result{Err: exec.ErrNotFound}
	return p, m
}

// runHostSetup runs ws ubuntu host setup with args, on a host with no socket of the fork service.
func runHostSetup(p enginecli.Env, rel setup.MiseRelease, args ...string) (status int, stdout, stderr string) {
	cfg := setupConfig{Mise: rel, Tree: setuptest.Tree(treeFiles), Forks: noForks}
	group := enginecli.Group("ubuntu", "Ubuntu", enginecli.Group("host", "the host", newSetupCmd(p, cfg, hostSetup)))
	return clitest.Run(p, []*cobra.Command{group}, "", append([]string{"ubuntu", "host", "setup"}, args...)...)
}

// The host's setup ends by its secrets key's recipient and fingerprint, which the Mac's add
// compares.
func TestHostSetupWritesTheHostsMiseAndRunsItsBootstrap(t *testing.T) {
	t.Parallel()
	rel := setupRelease(miseBody)
	p, m := hostProcess(rel)
	status, stdout, stderr := runHostSetup(p, rel)
	if status != 0 {
		t.Fatalf("status = %d, stderr = %q", status, stderr)
	}
	if got := string(m.Files[setup.MisercPath]); got != string(setup.Miserc("host")) {
		t.Errorf("miserc = %q", got)
	}
	if !ran(m, hostBootstrapLine) || ran(m, bootstrapLine) || ran(m, hostTaskLine) {
		t.Errorf("calls = %q", m.Calls)
	}
	if want := "secrets key: " + hostRecipient + " " + agekey.Fingerprint(hostRecipient) + "\n"; stdout != want {
		t.Errorf("stdout = %q, want %q", stdout, want)
	}
}

// The host keeps its guests' secrets: its setup alone runs the task, where the clone stands or by
// --secrets.
func TestHostSetupRunsTheTaskWhereTheClonesStandsOrBySecrets(t *testing.T) {
	t.Parallel()
	for name, mend := range map[string]func(m *effecttest.Machine) []string{
		"clone":     func(m *effecttest.Machine) []string { m.Dirs[cloneDir] = 0o700; return nil },
		"--secrets": func(*effecttest.Machine) []string { return []string{"--secrets"} },
	} {
		rel := setupRelease(miseBody)
		p, m := hostProcess(rel)
		if status, _, stderr := runHostSetup(p, rel, mend(m)...); status != 0 {
			t.Fatalf("%s: status = %d, stderr = %q", name, status, stderr)
		}
		if !ran(m, hostTaskLine) || ran(m, hostBootstrapLine) {
			t.Errorf("%s: calls = %q", name, m.Calls)
		}
	}
}

// A run that ended well without the secrets key's recipient fails, as the Mac would add no host by
// it.
func TestHostSetupFailsWithoutTheSecretsKeysRecipient(t *testing.T) {
	t.Parallel()
	for name, text := range map[string][]byte{"missing": nil, "garbled": []byte("ssh-ed25519 AAAA\n")} {
		rel := setupRelease(miseBody)
		p, m := hostProcess(rel)
		if text == nil {
			delete(m.Files, agekey.SecretsKeyPub)
		} else {
			m.Files[agekey.SecretsKeyPub] = text
		}
		if status, stdout, stderr := runHostSetup(p, rel); status != 1 || stdout != "" || !strings.Contains(stderr, agekey.SecretsKeyPub) {
			t.Errorf("%s: status = %d, stdout = %q, stderr = %q", name, status, stdout, stderr)
		}
	}
}

const hostPlanLine = hostBootstrapLine + " plan --detailed-exitcode"

func TestHostSetupPlansTheHostsBootstrap(t *testing.T) {
	t.Parallel()
	rel := setupRelease(miseBody)
	p, m := hostProcess(rel)
	standing(m, rel)
	m.Files[setup.MisercPath] = setup.Miserc("host")
	m.Results[hostPlanLine] = effecttest.Result{}
	if status, stdout, stderr := runHostSetup(p, rel, "--plan"); status != 0 || stdout != "" {
		t.Fatalf("status = %d, stdout = %q, stderr = %q", status, stdout, stderr)
	}
	if !ran(m, hostPlanLine) || indexOf(m, "run "+hostBootstrapLine+" status") >= 0 {
		t.Errorf("calls = %q", m.Calls)
	}
}

func TestHostSetupChecksTheHostsValuesBeforeAnyWrite(t *testing.T) {
	t.Parallel()
	for _, file := range []string{"---\nWS_BASE_SWAPPINESS: 400\n", "---\nWS_ZED_NOFILE: 1\n"} {
		rel := setupRelease(miseBody)
		p, m := hostProcess(rel)
		m.Files[hostVars] = []byte(file)
		status, _, stderr := runHostSetup(p, rel)
		if status != 1 || !strings.Contains(stderr, "edit "+hostVars+" by hand") {
			t.Errorf("%q: status = %d, stderr = %q", file, status, stderr)
		}
		leftNothing(t, m, false)
	}
}

func TestHostSetupRefusesAUser(t *testing.T) {
	t.Parallel()
	rel := setupRelease(miseBody)
	p, m := hostProcess(rel)
	p.Euid = 1000
	if status, _, stderr := runHostSetup(p, rel); status != 1 || !strings.Contains(stderr, "ws ubuntu host setup: run it as root") {
		t.Errorf("status = %d, stderr = %q", status, stderr)
	}
	leftNothing(t, m, false)
}

// A host's plan fetches the secrets' clone, which --plan's line says, and a guest's changes
// nothing.
func TestSetupsPlanSaysWhatItChanges(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		side setupSide
		want string
	}{{hostSetup, "and change nothing but the secrets' clone"}, {guestSetup, "and change nothing"}} {
		got := newSetupCmd(clitest.Env(), setupConfig{}, c.side).Flags().Lookup("plan").Usage
		if !strings.HasSuffix(got, c.want) {
			t.Errorf("the %s's --plan: %q, want it to end in %q", c.side.name, got, c.want)
		}
	}
}
