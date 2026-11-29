package secrets_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/macos/roles/secrets"
	"github.com/zadykian/ws/macos/roles/secrets/secretstest"
)

// labKnown is the known_hosts line of lab.
const labKnown = "lab " + labKey + "\n"

const (
	labKey         = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAILab"
	olderKey       = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIOld"
	otherKey       = "ssh-ed25519 AAAA"
	labDeploy      = "ecdsa-sha2-nistp256 AAAAE2VjZHNhLXNoYTItbmlzdHAyNTYLab"
	olderDeploy    = "ecdsa-sha2-nistp256 AAAAE2VjZHNhLXNoYTItbmlzdHAyNTYOld"
	olderKeeper    = "age1keeperwsaprevqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqq"
	deployKeysLine = secrets.GH + " api --paginate repos/o/n/keys"
	postKey        = secrets.GH + " api -X POST repos/o/n/keys -f title=ws-a -f key=" + labDeploy + " -F read_only=true"
	sealed         = "fnox-age-batch-v1:c2VhbGVk"
)

// startText is fnox.toml as init leaves it, with one value, and recipients that follow the nano's
// and the backup's.
const startText = `root = true
if_missing = "error"

[providers.age]
type = "age"

[providers.age.recipients]
nano = "age1yubikey1qnano"
backup = "age1qbackup"
%s
[secrets]
S1 = { provider = "age", value = "` + sealed + `" }
`

// profileText is ws-a's file, holding a value, with recipients that follow the nano's and the backup's.
const profileText = `[providers.host]
type = "age"

[providers.host.recipients]
nano = "age1yubikey1qnano"
backup = "age1qbackup"
%s
[secrets]
A1 = { provider = "host", value = "` + sealed + `" }
`

// holding is the repository's files once ws-a's recipient is key and each of more is a recipient of
// fnox.toml too, as "label = key" lines.
func holding(key string, more ...string) map[string]string {
	own := "ws-a = \"" + key + "\"\n"
	return map[string]string{
		secrets.SharedFile:          sprintf(startText, own+strings.Join(more, "\n")),
		secrets.ProfileFile("ws-a"): sprintf(profileText, own),
	}
}

func sprintf(format, arg string) string { return strings.Replace(format, "%s", arg, 1) }

// addMac is a Mac whose known_hosts holds the lines of known, and whose secrets repository holds files.
func addMac(files map[string]string, known string) *secretstest.Mac {
	m := effecttest.NewMachine()
	m.Files["/h/.ssh/known_hosts"] = []byte(known)
	return secretstest.New(m, files)
}

// hostKeysOn is the role on mac, for a user whose home is /h, saying what it does to out.
func hostKeysOn(mac *secretstest.Mac, out io.Writer) secrets.HostKeys {
	home := func(k string) string { return map[string]string{"HOME": "/h"}[k] }
	return secrets.HostKeys{M: mac, Getenv: home, Out: out, KeyFile: "/h/.config/fnox/age.txt"}
}

// labKeeper is what lab's setup leaves: its keeper and its agent's deploy key.
var labKeeper = secrets.Keeper{Recipient: keeperKey, DeployKey: labDeploy}

// add runs the add of labKeeper as hostname on mac, and gives what it said and its lines by hand.
func add(mac *secretstest.Mac, hostname string) (out string, byHand []string, err error) {
	var buf bytes.Buffer
	h := hostKeysOn(mac, &buf)
	byHand, err = h.Add(context.Background(), "lab", hostname, labKeeper)
	return buf.String(), byHand, err
}

// drop runs the drop of key as lab on mac, and gives what it said.
func drop(mac *secretstest.Mac, key string) (out string, err error) {
	var buf bytes.Buffer
	h := hostKeysOn(mac, &buf)
	err = h.Drop(context.Background(), "lab", key)
	return buf.String(), err
}

func callAt(calls []string, part string) int {
	return slices.IndexFunc(calls, func(c string) bool { return strings.Contains(c, part) })
}

func TestAddRunsGitGhAndFnoxInOrder(t *testing.T) {
	mac := addMac(map[string]string{secrets.SharedFile: sprintf(startText, "")}, labKnown)
	out, _, err := add(mac, "ws-a")
	if err != nil {
		t.Fatalf("Add: %v", err)
	}
	at := -1
	for _, part := range []string{" git clone ", deployKeysLine, " fnox reencrypt -p age -f", postKey,
		secrets.GH + " pr create", secrets.GH + " pr merge"} {
		i := callAt(mac.Calls, part)
		if i <= at {
			t.Fatalf("%q comes at %d, after %d, in\n%q", part, i, at, mac.Calls)
		}
		at = i
	}
	want := secrets.Change{Topic: "add-ws-a", Title: "chore: add the keeper of ws-a",
		Body: "Added by ws macos secrets add lab.", Files: []string{"fnox.toml", "fnox.ws-a.toml"}}
	landed := mac.Landed()
	if len(landed) != 1 || landed[0].Topic != want.Topic || landed[0].Title != want.Title ||
		landed[0].Body != want.Body || !slices.Equal(landed[0].Files, want.Files) {
		t.Errorf("Add landed %+v, want %+v", landed, want)
	}
	if fnoxed := mac.Fnoxed(); len(fnoxed) != 1 {
		t.Errorf("Add ran fnox %q, want one reencrypt of fnox.toml: the new profile holds no value", fnoxed)
	}
	if !strings.Contains(mac.Files()["fnox.ws-a.toml"], keeperKey) || !strings.Contains(out, secretstest.Pull) {
		t.Errorf("Add left the profile %q and said %q, want the keeper there and the link", mac.Files(), out)
	}
}

func TestAddOpensNoPullRequestWhereNothingChanged(t *testing.T) {
	mac := addMac(holding(keeperKey), labKnown)
	mac.Keys = []secrets.DeployKey{{ID: 5, Title: "ws-a", Key: labDeploy, ReadOnly: true}}
	out, _, err := add(mac, "ws-a")
	if err != nil || !strings.Contains(out, "the secrets already hold the keeper of ws-a") {
		t.Fatalf("Add of a key in place: %v, said %q", err, out)
	}
	if len(mac.Fnoxed()) != 0 || len(mac.Landed()) != 0 || callAt(mac.Calls, " -X ") >= 0 {
		t.Errorf("Add of a key in place ran fnox, landed or changed a deploy key: %q", mac.Calls)
	}
}

func TestAddReplacesARebuiltHostsKeeperAndDeployKey(t *testing.T) {
	mac := addMac(holding(olderKeeper), labKnown)
	mac.Keys = []secrets.DeployKey{{ID: 7, Title: "ws-a", Key: olderDeploy, ReadOnly: true}}
	if _, _, err := add(mac, "ws-a"); err != nil {
		t.Fatalf("Add of a rebuilt server: %v", err)
	}
	deleted, posted := callAt(mac.Calls, secrets.GH+" api -X DELETE repos/o/n/keys/7"), callAt(mac.Calls, postKey)
	pull := callAt(mac.Calls, secrets.GH+" pr create")
	if deleted < 0 || posted < deleted || pull < posted {
		t.Errorf("the older deploy key goes at %d, the new one comes at %d, the pull request opens at %d, want "+
			"that order", deleted, posted, pull)
	}
	want := [][]string{{"reencrypt", "-p", "age", "-f"}, {"-P", "ws-a", "reencrypt", "-p", "host", "-f"}}
	if !slices.EqualFunc(mac.Fnoxed(), want, slices.Equal) {
		t.Errorf("Add ran fnox %q, want %q", mac.Fnoxed(), want)
	}
	if files := mac.Files(); strings.Contains(files["fnox.toml"]+files["fnox.ws-a.toml"], olderKeeper) {
		t.Errorf("the older keeper stays in %q", files)
	}
}

// The user compares a keeper that the secrets lack, before the Nano's touch; a no changes nothing.
func TestAddAsksBeforeANewKeeperGoesIn(t *testing.T) {
	for _, answer := range []error{nil, errors.New("the keeper of lab is not the console's")} {
		mac := addMac(holding(olderKeeper), labKnown)
		asked := 0
		h := hostKeysOn(mac, io.Discard)
		h.Confirm = func(context.Context) error {
			asked++
			if len(mac.Fnoxed()) > 0 {
				t.Error("Confirm runs after fnox")
			}
			return answer
		}
		_, err := h.Add(context.Background(), "lab", "ws-a", labKeeper)
		if asked != 1 || !errors.Is(err, answer) {
			t.Errorf("answer %v: asked %d times, Add gives %v", answer, asked, err)
		}
		if answer != nil && (len(mac.Fnoxed()) > 0 || len(mac.Landed()) > 0 || callAt(mac.Calls, " -X ") >= 0) {
			t.Errorf("a no still ran fnox, landed or changed a deploy key: %q", mac.Calls)
		}
	}
	mac := addMac(holding(keeperKey), labKnown)
	h := hostKeysOn(mac, io.Discard)
	h.Confirm = func(context.Context) error { return errors.New("asked") }
	if _, err := h.Add(context.Background(), "lab", "ws-a", labKeeper); err != nil {
		t.Errorf("Add of a keeper in place asks: %v", err)
	}
}

// lab comes back as ws-b with labKey. ws-a's olderKey stays in the secrets, which known_hosts no
// longer holds, and the other key is in known_hosts, so that it stays out of the list.
func TestAddListsTheKeysThatKnownHostsLacks(t *testing.T) {
	mac := addMac(holding(olderKey, "ws-c = \""+otherKey+"\""), "ws "+otherKey+"\n"+labKnown)
	mac.Keys = []secrets.DeployKey{{ID: 7, Title: "ws-a", Key: olderKey, ReadOnly: true},
		{ID: 8, Title: "ws-c", Key: otherKey, ReadOnly: true}}
	_, byHand, err := add(mac, "ws-b")
	if err != nil {
		t.Fatalf("Add: %v", err)
	}
	want := "By hand: the secrets hold " + olderKey + " under ws-a, a key of no host in known_hosts: where no " +
		"server holds it now, as after a rebuild, drop it from the secrets' recipients and deploy keys"
	if len(byHand) != 1 || byHand[0] != want {
		t.Errorf("Add lists %q, want the one line %q", byHand, want)
	}
}

func TestDropLandsTheChangeBeforeItDeletesTheDeployKey(t *testing.T) {
	mac := addMac(holding(labKey), labKnown)
	mac.Keys = []secrets.DeployKey{{ID: 5, Title: "ws-a", Key: labKey, ReadOnly: true}}
	out, err := drop(mac, labKey)
	if err != nil {
		t.Fatalf("Drop: %v", err)
	}
	at := -1
	for _, part := range []string{" git clone ", deployKeysLine, " fnox reencrypt -p age -f", secrets.GH + " pr create",
		secrets.GH + " pr merge", secrets.GH + " api -X DELETE repos/o/n/keys/5"} {
		i := callAt(mac.Calls, part)
		if i <= at {
			t.Fatalf("%q comes at %d, after %d, in\n%q", part, i, at, mac.Calls)
		}
		at = i
	}
	want := secrets.Change{Topic: "remove-ws-a", Title: "chore: remove the host key of ws-a",
		Body: "Removed by ws macos remove lab.", Files: []string{"fnox.toml", "fnox.ws-a.toml"}}
	landed := mac.Landed()
	if len(landed) != 1 || landed[0].Topic != want.Topic || landed[0].Title != want.Title ||
		landed[0].Body != want.Body || !slices.Equal(landed[0].Files, want.Files) {
		t.Errorf("Drop landed %+v, want %+v", landed, want)
	}
	// The guest's profile goes whole, so fnox encrypts the shared values alone again.
	wantFnox := [][]string{{"reencrypt", "-p", "age", "-f"}}
	if !slices.EqualFunc(mac.Fnoxed(), wantFnox, slices.Equal) {
		t.Errorf("Drop ran fnox %q, want %q", mac.Fnoxed(), wantFnox)
	}
	files := mac.Files()
	if _, ok := files["fnox.ws-a.toml"]; ok || strings.Contains(files["fnox.toml"], labKey) {
		t.Errorf("Drop left the files %q, want ws-a's profile gone and the key out of fnox.toml", files)
	}
	if !strings.HasPrefix(out, "opened "+secretstest.Pull) {
		t.Errorf("Drop said %q, want the pull request first", out)
	}
}

func TestDropOfAKeyThatIsNoRecipientLandsNothing(t *testing.T) {
	mac := addMac(map[string]string{secrets.SharedFile: sprintf(startText, "")}, labKnown)
	mac.Keys = []secrets.DeployKey{{ID: 9, Title: "ws-old", Key: labKey, ReadOnly: true},
		{ID: 4, Title: "ws-b", Key: olderKey, ReadOnly: true}}
	out, err := drop(mac, labKey)
	if err != nil || !strings.Contains(out, "the secrets' recipients hold no host key of lab") {
		t.Fatalf("Drop of no recipient: %v, said %q", err, out)
	}
	if len(mac.Fnoxed()) != 0 || len(mac.Landed()) != 0 {
		t.Errorf("Drop of no recipient ran fnox %q or landed %+v", mac.Fnoxed(), mac.Landed())
	}
	if callAt(mac.Calls, "keys/9") < 0 || callAt(mac.Calls, "keys/4") >= 0 {
		t.Errorf("Drop must delete the deploy key of the key alone, whatever its title: %q", mac.Calls)
	}
}

func TestDropDeletesNoDeployKeyWhereTheLandingFails(t *testing.T) {
	mac := addMac(holding(labKey), labKnown)
	mac.Keys = []secrets.DeployKey{{ID: 5, Title: "ws-a", Key: labKey, ReadOnly: true}}
	mac.Results[secrets.GH+" pr checks "+secretstest.Pull+" --json name,bucket"] = effecttest.Result{
		Out: []byte(`[{"name":"values","bucket":"fail"},{"name":"gitleaks","bucket":"pass"}]`)}
	if _, err := drop(mac, labKey); err == nil {
		t.Fatal("Drop of a landing whose check fails gives no error")
	}
	if callAt(mac.Calls, " -X DELETE ") >= 0 {
		t.Errorf("Drop deleted a deploy key after a failed landing: %q", mac.Calls)
	}
}
