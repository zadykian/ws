package secrets_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"filippo.io/age"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/macos/roles/secrets"
)

// The change of a later run, which declares one input that fnoxWrote lacks.
const (
	inputsTitle = "chore: declare the inputs of a newer release"
	inputsBody  = "The inputs that a newer release of ws declares, each empty: WS_GIT_TOKENS."
)

// fnoxFleet is fnoxWrote once init added the fleet key, and fleetSealed its fleet.age.
const (
	fnoxFleet = `root = true
if_missing = "error"

[providers.age]
type = "age"

[providers.age.recipients]
nano = "` + recipientB + `"
backup = "` + backupKey + `"
fleet = "` + fleetKey + `"
ws-a = "` + hostRecipient + `"

[secrets]
WS_GITHUB_APP_PRIVATE_KEY= { provider = "age", value = "YWdl" }
OTEL_CLAUDE_EXPORTER_OTLP_ENDPOINT= { provider = "age", value = "YWdl" }
`
	fleetSealed = "-----BEGIN AGE ENCRYPTED FILE-----\nYWdl\n-----END AGE ENCRYPTED FILE-----\n"
)

// fleetMac is initMac whose clone holds fnoxFleet and its fleet.age, and whose key file the stub.
func fleetMac(inputs ...string) *effecttest.Machine {
	m := initMac(inputsTitle, inputsBody, inputs...)
	m.Files[sharedFile], m.Files[fleetFile], m.Files[keyFile] = []byte(fnoxFleet), []byte(fleetSealed), []byte(stubText)
	return m
}

// unread is a stdin that a test must not read.
type unread struct{ t *testing.T }

func (u unread) Read([]byte) (int, error) {
	u.t.Error("init read its stdin")
	return 0, nil
}

func TestInitAgainDeclaresTheNewInputsAlone(t *testing.T) {
	m := fleetMac("OTEL_CLAUDE_EXPORTER_OTLP_ENDPOINT", "WS_GITHUB_APP_PRIVATE_KEY", "WS_GIT_TOKENS")
	m.Results[initStatus] = effecttest.Result{Out: []byte(" M fnox.toml\n")}
	i, out := initOn(m, unread{t}, nil)
	if err := i.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if n := count(m.Calls, "run "+fnoxSet); n != 1 || count(m.Calls, "run "+fnoxSet+"WS_GIT_TOKENS ") != 1 {
		t.Errorf("init ran fnox set %d times, want once, of WS_GIT_TOKENS: %q", n, m.Calls)
	}
	if string(m.Files[sharedFile]) != fnoxFleet || slices.ContainsFunc(m.Calls, written) {
		t.Errorf("init wrote a file where fnox alone changes fnox.toml: %q", m.Calls)
	}
	if strings.Contains(out.String(), "backup key") || count(m.Calls, "run "+mergeLine) != 1 {
		t.Errorf("init printed a backup or merged nothing:\n%s", out)
	}
}

func TestInitAgainWithNothingNewOpensNothing(t *testing.T) {
	m := fleetMac("OTEL_CLAUDE_EXPORTER_OTLP_ENDPOINT", "WS_GITHUB_APP_PRIVATE_KEY")
	i, out := initOn(m, unread{t}, nil)
	if err := i.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if count(m.Calls, "run "+fnoxSet) != 0 || count(m.Calls, "run "+switchLine) != 0 || slices.ContainsFunc(m.Calls, written) {
		t.Errorf("init with nothing new declared, wrote or committed: %q", m.Calls)
	}
	if want := "o/n holds the three recipients and every input: nothing to land\n"; !strings.HasSuffix(out.String(), want) {
		t.Errorf("init with nothing new says\n%s\nwant it to end with %q", out, want)
	}
}

func TestInitRefusesAFnoxTomlWithoutBothRecipients(t *testing.T) {
	m := initMac(inputsTitle, inputsBody, "WS_GITHUB_APP_PRIVATE_KEY")
	m.Files[sharedFile] = []byte(strings.Replace(fnoxWrote, "backup = ", "spare = ", 1))
	i, _ := initOn(m, unread{t}, nil)
	err := i.Run(context.Background())
	if err == nil || !strings.Contains(err.Error(), "no recipient backup") {
		t.Errorf("a fnox.toml without backup gives %v, want an error naming backup", err)
	}
	if count(m.Calls, "run "+secrets.Plugin) != 0 || count(m.Calls, "run "+fnoxSet) != 0 {
		t.Errorf("init went on past a fnox.toml without backup: %q", m.Calls)
	}
}

func TestInitRefusesWhileItsPullRequestIsOpen(t *testing.T) {
	m := initMac(startTitle, startBody, "WS_GITHUB_APP_PRIVATE_KEY")
	m.Results[pullsLine] = effecttest.Result{Out: []byte("ws/add-ws-a-20261119-170000\thttps://github.com/o/n/pull/4\n" +
		"ws/init-20261119-170000\thttps://github.com/o/n/pull/3\n")}
	i, out := initOn(m, unread{t}, nil)
	i.NewBackup = func() (*age.X25519Identity, error) {
		t.Error("init made a backup while its pull request is open")
		return nil, errors.New("no backup")
	}
	err := i.Run(context.Background())
	if err == nil || !strings.Contains(err.Error(), "https://github.com/o/n/pull/3 is still open") ||
		strings.Contains(err.Error(), "pull/4") {
		t.Errorf("init with its pull request open gives %v, want an error naming that one alone", err)
	}
	if count(m.Calls, "run "+secrets.Plugin) != 0 || count(m.Calls, "run "+fnoxSet) != 0 || out.Len() != 0 {
		t.Errorf("init went on past its open pull request: %q, saying %q", m.Calls, out)
	}
	if m.Calls[len(m.Calls)-1] != "run rm -rf "+cloneBase {
		t.Errorf("the clone stays: %q", m.Calls)
	}
}

func TestInitFailsWhereFnoxLeavesFnoxTomlAsItWas(t *testing.T) {
	m := fleetMac("OTEL_CLAUDE_EXPORTER_OTLP_ENDPOINT", "WS_GITHUB_APP_PRIVATE_KEY", "WS_GIT_TOKENS")
	m.Results[initStatus] = effecttest.Result{}
	i, _ := initOn(m, unread{t}, nil)
	err := i.Run(context.Background())
	if err == nil || !strings.Contains(err.Error(), "nothing landed: WS_GIT_TOKENS stay undeclared") {
		t.Errorf("a fnox set that leaves fnox.toml as it was gives %v, want an error that nothing landed", err)
	}
	if count(m.Calls, "run "+switchLine) != 0 {
		t.Errorf("init committed with no change: %q", m.Calls)
	}
}

// A fnox.toml that init started before the fleet key takes it by one pull request. Its file and its
// recipient land with the shared values encrypted again, which takes the Nano's touch.
func TestInitAddsTheFleetKeyToAStartedFileByOnePullRequest(t *testing.T) {
	title := "chore: add the fleet key"
	body := "The recipient fleet, whose identity fleet.age holds, sealed to nano and backup alone. Every value " +
		"is encrypted again. " + inputsBody
	m := initMac(title, body, "OTEL_CLAUDE_EXPORTER_OTLP_ENDPOINT", "WS_GITHUB_APP_PRIVATE_KEY", "WS_GIT_TOKENS")
	m.Files[sharedFile], m.Files[keyFile] = []byte(fnoxWrote), []byte(stubText)
	// A fleet.age that no recipient names opens nothing, and the new one replaces it.
	m.Files[fleetFile] = []byte("left over\n")
	reencryptLine := strings.TrimSuffix(fnoxSet, "set ") + "reencrypt -p age -f"
	m.Results[reencryptLine] = effecttest.Result{}
	m.Results[initStatus] = effecttest.Result{Out: []byte(" M fnox.toml\n M fleet.age\n")}
	i, out := initOn(m, unread{t}, nil)
	if err := i.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	sealed := i.Age.(*sealAge).ids
	if len(sealed) != 1 {
		t.Fatalf("init sealed %d fleet keys, want one", len(sealed))
	}
	want := strings.Replace(fnoxWrote, "ws-a = ", "fleet = \""+sealed[0].Recipient().String()+"\"\nws-a = ", 1)
	if string(m.Files[sharedFile]) != want {
		t.Errorf("fnox.toml is\n%s\nwant\n%s", m.Files[sharedFile], want)
	}
	if got := string(m.Files[fleetFile]); got != "sealed to "+recipientB+" "+backupKey+"\n" {
		t.Errorf("fleet.age is %q, want it sealed to the Nano and the backup", got)
	}
	if count(m.Calls, "run "+reencryptLine) != 1 || count(m.Calls, "run "+mergeLine) != 1 {
		t.Errorf("init encrypted the values again or merged other than once: %q", m.Calls)
	}
	if strings.Contains(out.String(), "backup key") {
		t.Errorf("init made a backup for a started file:\n%s", out)
	}
}

// A recipient fleet whose identity's file is gone would leave the hosts with no key to be sent.
func TestInitRefusesARecipientFleetWithoutItsFile(t *testing.T) {
	m := fleetMac("WS_GITHUB_APP_PRIVATE_KEY")
	delete(m.Files, fleetFile)
	i, _ := initOn(m, unread{t}, nil)
	err := i.Run(context.Background())
	if err == nil || !strings.Contains(err.Error(), "fleet.age is gone: restore it from the repository's history") {
		t.Errorf("a recipient fleet without fleet.age gives %v, want a refusal", err)
	}
	if count(m.Calls, "run "+secrets.Plugin) != 0 || slices.ContainsFunc(m.Calls, written) || len(i.Age.(*sealAge).ids) != 0 {
		t.Errorf("init went on past a missing fleet.age: %q", m.Calls)
	}
}
