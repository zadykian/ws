package cli

import (
	"errors"
	"io"
	"slices"
	"strings"
	"testing"

	"filippo.io/age"
	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/cli/clitest"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/macos/roles/secrets"
	"github.com/zadykian/ws/macos/roles/secrets/secretstest"
	"github.com/zadykian/ws/macos/values"
)

// The lines that ws macos servers enroll lab runs on lab.
const (
	bootLine   = "ssh host.lab " + firstBootLine
	cloneLine  = "ssh host.lab test -e /var/lib/ws/secrets"
	sealLine   = "ssh host.lab /usr/local/bin/ws ubuntu host secrets-key fleet"
	emptyLine  = "ssh host.lab cat /var/lib/ws/secrets-key/empty-inputs"
	guestsLine = "ssh host.lab test ! -d /var/lib/ws/keys/guests || find /var/lib/ws/keys/guests " +
		"-mindepth 2 -maxdepth 2 -name sign.pub"
	guestDirs  = "/var/lib/ws/keys/guests/"
	sealedText = "-----BEGIN AGE ENCRYPTED FILE-----\nthe fleet key\n-----END AGE ENCRYPTED FILE-----\n"
	// olderDeploy is the deploy key of the host that lab named before.
	olderDeploy = "ecdsa-sha2-nistp256 AAAAE2VjZHNhLXNoYTItbmlzdHAyNTYOld"
)

// The runs of lab's setup that enroll starts and follows: a new host's first, and the one under the secrets.
var (
	firstFollow = "ssh host.lab " + firstRun.line()
	followRun   = "ssh host.lab " + fetchRun.line()
)

// fleetAge opens sealedText to the fleet's identity by the Nano's stub alone, and counts the
// touches. It seals a file to its recipients by name.
type fleetAge struct {
	fleet   *age.X25519Identity
	touches *int
}

func (a fleetAge) Decrypt(sealed []byte, ids []string) ([]byte, error) {
	if string(sealed) != sealedText || !slices.Contains(ids, "AGE-PLUGIN-YUBIKEY-1QQQ") {
		return nil, errors.New("no identity opens it")
	}
	*a.touches++
	return []byte(a.fleet.String() + "\n"), nil
}

func (fleetAge) Encrypt(_ []byte, to []string) ([]byte, error) {
	return []byte("sealed to " + strings.Join(to, " ") + "\n"), nil
}

// fleetSeam puts fleetAge in place of the Mac's age for the test, and returns the fleet's identity
// that it opens sealedText to. It adds fleet.age to files, and names its key in their fnox.toml.
func fleetSeam(t *testing.T, files map[string]string) (*age.X25519Identity, *int) {
	t.Helper()
	fleet, err := age.GenerateX25519Identity()
	if err != nil {
		t.Fatal(err)
	}
	touches := new(int)
	kept := macAge
	macAge = func(io.Writer) secrets.Age { return fleetAge{fleet: fleet, touches: touches} }
	t.Cleanup(func() { macAge = kept })
	files[secrets.FleetFile] = sealedText
	files[secrets.SharedFile] = strings.Replace(files[secrets.SharedFile], "age1qfleet", fleet.Recipient().String(), 1)
	return fleet, touches
}

// enrollFixture is labFixture with fleet.age in the secrets, which the Nano opens to the returned
// identity. lab offers the host key that known_hosts holds. It has booted and had no setup yet. Its runs
// and the Mac's bootstrap pass. Its deploy key is no deploy key of the repository yet, and it has no guest.
func enrollFixture(t *testing.T) (enginecli.Env, *secretstest.Mac, *age.X25519Identity, *int) {
	t.Helper()
	files := map[string]string{secrets.SharedFile: sharedText}
	fleet, touches := fleetSeam(t, files)
	p, mac := labFixture(files)
	for _, line := range []string{bootLine, firstFollow, sealLine, followRun, guestsLine, emptyLine, strings.TrimPrefix(macBootstrapCall, "run ")} {
		mac.Results[line] = effecttest.Result{}
	}
	mac.Results[cloneLine] = effecttest.Result{Err: effecttest.ExitError(1)}
	mac.Results[signingList] = effecttest.Result{}
	offers(mac, labKey)
	return p, mac, fleet, touches
}

func enrollWs(p enginecli.Env, stdin string) (status int, stdout, stderr string) {
	return clitest.Run(p, []*cobra.Command{Command(p)}, stdin, "macos", "servers", "enroll", "lab")
}

func TestEnrollSendsTheFleetKeyOnStdinAlone(t *testing.T) { //nolint:paralleltest // it sets macAge, which other tests read
	p, mac, fleet, touches := enrollFixture(t)
	status, stdout, stderr := enrollWs(p, "")
	if status != 0 {
		t.Fatalf("enroll: status = %d, stderr = %q", status, stderr)
	}
	if *touches != 1 || !slices.Contains(mac.Inputs, fleet.String()+"\n") || callAt(mac.Calls, sealLine) < 0 {
		t.Errorf("touches %d, inputs %q: want one touch and the fleet key alone on %q's stdin", *touches, mac.Inputs, sealLine)
	}
	for where, text := range map[string]string{"stdout": stdout, "stderr": stderr, "the calls": strings.Join(mac.Calls, "\n")} {
		if strings.Contains(text, "AGE-SECRET-KEY-1") {
			t.Errorf("%s hold an identity: %q", where, text)
		}
	}
}

// The host's key is trusted first. The Nano's touch comes before the waits on the boot and the first
// setup, which a wrong hostname stops. The fleet key is sealed once GitHub holds the deploy key. The
// run under the secrets follows, the reads of the host, and the Mac's bootstrap last. A second enroll
// runs no first setup, and changes no deploy key.
func TestEnrollRunsItsStepsInOrder(t *testing.T) { //nolint:paralleltest // it sets macAge, which other tests read
	p, mac, _, _ := enrollFixture(t)
	if status, _, stderr := enrollWs(p, ""); status != 0 {
		t.Fatalf("enroll: status = %d, stderr = %q", status, stderr)
	}
	at := -1
	for _, part := range []string{findLab, scanLab, " git clone ", secretstest.PullsLine, bootLine, hostnameLine, cloneLine, firstFollow,
		deployLine, keysLine, postLine, sealLine, followRun, guestsLine, emptyLine, macBootstrapCall} {
		i := callAt(mac.Calls, part)
		if i <= at {
			t.Fatalf("%q comes at %d, after %d, in\n%q", part, i, at, mac.Calls)
		}
		at = i
	}
	if len(mac.Landed()) != 0 || len(mac.Fnoxed()) != 0 {
		t.Errorf("enroll landed or ran fnox: %q", mac.Calls)
	}
	p, mac, _, _ = enrollFixture(t)
	mac.Results[cloneLine] = effecttest.Result{}
	mac.Keys = []secrets.DeployKey{{ID: 5, Title: "lab", Key: labDeploy, ReadOnly: true}}
	if status, _, stderr := enrollWs(p, ""); status != 0 || callAt(mac.Calls, " -X ") >= 0 || callAt(mac.Calls, firstFollow) >= 0 {
		t.Errorf("a second enroll: status = %d, stderr = %q, calls %q", status, stderr, mac.Calls)
	}
}

// The deploy key titled lab holds another key, which the question names. A no changes no deploy key, and
// seals no fleet key, which would start the host's fetch, and runs nothing.
func TestEnrollAsksBeforeItTakesADeployKey(t *testing.T) { //nolint:paralleltest // it sets macAge, which other tests read
	for stdin, ok := range map[string]bool{"yes\n": true, "no\n": false} {
		p, mac, _, _ := enrollFixture(t)
		mac.Keys = []secrets.DeployKey{{ID: 7, Title: "lab", Key: olderDeploy, ReadOnly: true}}
		status, _, stderr := enrollWs(p, stdin)
		for _, part := range []string{"The deploy key of lab replaces:",
			"the deploy key lab, of another key, goes, and a host that still holds it fetches the secrets no more", "May they go?"} {
			if !strings.Contains(stderr, part) {
				t.Errorf("the answer %q: stderr = %q, want %q in it", stdin, stderr, part)
			}
		}
		changed := callAt(mac.Calls, " -X DELETE ") >= 0 && callAt(mac.Calls, postLine) >= 0
		if (status == 0) != ok || changed != ok || (callAt(mac.Calls, sealLine) >= 0) != ok ||
			(callAt(mac.Calls, followRun) >= 0) != ok {
			t.Errorf("the answer %q: status = %d, calls %q", stdin, status, mac.Calls)
		}
	}
}

// The run's failure is enroll's, and the Mac's bootstrap is left out. Its error says that the guests'
// signing keys wait for another enroll.
func TestEnrollExitsWithTheRunsResult(t *testing.T) { //nolint:paralleltest // it sets macAge, which other tests read
	p, mac, _, _ := enrollFixture(t)
	mac.Results[followRun] = effecttest.Result{Err: effecttest.ExitError(1)}
	status, _, stderr := enrollWs(p, "")
	want := "the setup under the secrets on lab failed: exit status 1: read journalctl -u ws-secrets-fetch.service " +
		"there, mend what it names and enroll again, which then adds the guests' signing keys"
	if status != 1 || !strings.Contains(stderr, want) {
		t.Errorf("status = %d, stderr = %q; want 1 and %q", status, stderr, want)
	}
	if callAt(mac.Calls, macBootstrapCall) >= 0 {
		t.Errorf("enroll ran the Mac's bootstrap after a failed run: %q", mac.Calls)
	}
}

func TestEnrollRefuses(t *testing.T) { //nolint:paralleltest // it sets macAge, which other tests read
	for _, c := range []struct {
		name, want string
		set        func(p *enginecli.Env, m *secretstest.Mac)
	}{
		{"root", "not root", func(p *enginecli.Env, _ *secretstest.Mac) { p.Euid = 0 }},
		{"a bad file of its own", `servers/lab/values.yml: WS_SLOT="999" is not a number`,
			func(_ *enginecli.Env, m *secretstest.Mac) {
				m.Machine.Files["/etc/ws/servers/lab/values.yml"] = []byte(values.Text("WS_SLOT", "999"))
			}},
		{"no fnox key file", "secrets init first",
			func(_ *enginecli.Env, m *secretstest.Mac) { delete(m.Machine.Files, fnoxKeyFile) }},
		{"a change that waits", "waits in https://github.com/o/n/pull/9: merge it once its checks pass, or close it, " +
			"then enroll again", func(_ *enginecli.Env, m *secretstest.Mac) {
			m.Results[secretstest.PullsLine] = effecttest.Result{Out: []byte("ws/fleet-20261212-101010\thttps://github.com/o/n/pull/9\n")}
		}},
		{"no fleet.age", "fleet.age is gone: restore it from the repository's history",
			func(_ *enginecli.Env, m *secretstest.Mac) { delete(m.Machine.Files, m.Dir+"/"+secrets.FleetFile) }},
		{"no recipient fleet", "fnox.toml has no recipient fleet: run ws macos secrets init first",
			func(_ *enginecli.Env, m *secretstest.Mac) {
				m.Machine.Files[m.Dir+"/"+secrets.SharedFile] = []byte(noFleetText)
			}},
		{"a fleet key of another recipient", "fleet.age holds another key than the recipient fleet of fnox.toml",
			func(_ *enginecli.Env, m *secretstest.Mac) {
				m.Machine.Files[m.Dir+"/"+secrets.SharedFile] = []byte(sharedText)
			}},
		{"an ed25519 deploy key", "deploy.pub holds no key of the form ecdsa-sha2-nistp256",
			func(_ *enginecli.Env, m *secretstest.Mac) {
				m.Results[deployLine] = effecttest.Result{Out: []byte(labKey + " root@lab\n")}
			}},
		{"a seal that fails", "cannot seal the fleet key on lab", func(_ *enginecli.Env, m *secretstest.Mac) {
			m.Results[sealLine] = effecttest.Result{Err: effecttest.ExitError(1)}
		}},
	} {
		p, mac, _, _ := enrollFixture(t)
		c.set(&p, mac)
		status, _, stderr := enrollWs(p, "")
		if status == 0 || !strings.Contains(stderr, c.want) || callAt(mac.Calls, followRun) >= 0 {
			t.Errorf("%s: status = %d, stderr = %q; want a refusal %q and no run", c.name, status, stderr, c.want)
		}
	}
}

func TestEnrollRefusesAnArgumentThatNamesNoServer(t *testing.T) {
	t.Parallel()
	for want, args := range map[string][]string{
		"accepts 1 arg(s), received 0":                                    nil,
		"accepts 1 arg(s), received 2":                                    {"lab", "srv"},
		"Lab is not a server's name: " + values.NameForm:                  {"Lab"},
		"no server named hub in /etc/ws/servers, which holds lab and srv": {"hub"},
	} {
		p, m := removeFixture()
		status, _, stderr := runWs(p, append([]string{"macos", "servers", "enroll"}, args...)...)
		if status == 0 || !strings.Contains(stderr, want) || len(called(m, "run")) != 0 {
			t.Errorf("enroll %q: status = %d, stderr = %q, calls %q; want a refusal %q and no run", args, status, stderr, m.Calls, want)
		}
	}
}

func TestEnrollWithNoServerSaysHowToAddOne(t *testing.T) {
	t.Parallel()
	p := withEnv(fakeProcess(), map[string]string{"WS_SERVERS": "/e/servers"})
	status, _, stderr := runWs(p, "macos", "servers", "enroll", "lab")
	if status != 1 || !strings.Contains(stderr, "no server in /e/servers: add one by ws macos servers add NAME") {
		t.Errorf("status = %d, stderr = %q", status, stderr)
	}
}

// The lines of lab's guests' signing keys: main's stands at GitHub, dev's not yet, and new's is not
// made yet.
const (
	signingList = secrets.GH + " api --paginate user/ssh_signing_keys --jq .[] | [.id, .title, .key] | @tsv"
	mainSign    = "ecdsa-sha2-nistp256 AAAAE2VjZHNhLXNoYTItbmlzdHAyNTYMain"
	devSign     = "ecdsa-sha2-nistp256 AAAAE2VjZHNhLXNoYTItbmlzdHAyNTYDev"
	devPost     = secrets.GH + " api -X POST user/ssh_signing_keys -f title=dev@lab -f key=" + devSign
)

func signingGuests(mac *secretstest.Mac) {
	mac.Results[guestsLine] = effecttest.Result{Out: []byte(guestDirs + "dev/sign.pub\n" + guestDirs + "main/sign.pub\n")}
	mac.Results["ssh host.lab cat "+guestDirs+"main/sign.pub"] = effecttest.Result{Out: []byte(mainSign + " main\n")}
	mac.Results["ssh host.lab cat "+guestDirs+"dev/sign.pub"] = effecttest.Result{Out: []byte(devSign + " dev\n")}
	mac.Results[signingList] = effecttest.Result{Out: []byte("3\tmain@lab\t" + mainSign + "\n")}
	mac.Results[devPost] = effecttest.Result{}
}

// The keys go after the run, which made the guests. A failed run adds none.
func TestEnrollAddsTheSigningKeysAfterTheRun(t *testing.T) { //nolint:paralleltest // it sets macAge, which other tests read
	p, mac, _, _ := enrollFixture(t)
	signingGuests(mac)
	status, stdout, stderr := enrollWs(p, "")
	if status != 0 || callAt(mac.Calls, devPost) <= callAt(mac.Calls, followRun) {
		t.Fatalf("status = %d, stderr = %q, calls %q: want dev's key added after the run", status, stderr, mac.Calls)
	}
	if !strings.Contains(stdout, "added the signing key dev@lab\n") || strings.Contains(stdout, "main@lab") {
		t.Errorf("stdout = %q, calls %q: want dev's key alone added", stdout, mac.Calls)
	}
	p, mac, _, _ = enrollFixture(t)
	signingGuests(mac)
	mac.Results[followRun] = effecttest.Result{Err: effecttest.ExitError(1)}
	if status, _, _ := enrollWs(p, ""); status == 0 || callAt(mac.Calls, guestsLine) >= 0 {
		t.Errorf("a failed run: status = %d, calls %q, want no read of the guests' keys", status, mac.Calls)
	}
}

// ssh's exit 255 is a lost link, not a failed run, which goes on on the host. The guests' signing
// keys wait for an enroll once it ends.
func TestEnrollTellsALostSshFromAFailedRun(t *testing.T) { //nolint:paralleltest // it sets macAge, which other tests read
	p, mac, _, _ := enrollFixture(t)
	signingGuests(mac)
	mac.Results[followRun] = effecttest.Result{Err: effecttest.ExitError(255)}
	status, _, stderr := enrollWs(p, "")
	want := "ssh lost lab, where the setup under the secrets may go on: journalctl -fu ws-secrets-fetch.service there " +
		"follows it, and another enroll joins it, then adds the guests' signing keys"
	if status != 1 || !strings.Contains(stderr, want) || strings.Contains(stderr, "failed") {
		t.Errorf("status = %d, stderr = %q; want 1 and %q", status, stderr, want)
	}
	if callAt(mac.Calls, guestsLine) >= 0 {
		t.Errorf("enroll read the guests' keys after a lost run: %q", mac.Calls)
	}
}
