package secrets_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/macos/roles/secrets"
	"github.com/zadykian/ws/macos/roles/secrets/secretstest"
)

const labKnown = "lab " + labKey + "\n"

const (
	labKey         = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAILab"
	olderKey       = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIOld"
	otherKey       = "ssh-ed25519 AAAA"
	labDeploy      = "ecdsa-sha2-nistp256 AAAAE2VjZHNhLXNoYTItbmlzdHAyNTYLab"
	olderDeploy    = "ecdsa-sha2-nistp256 AAAAE2VjZHNhLXNoYTItbmlzdHAyNTYOld"
	olderRecipient = "age1seckeywsaprevqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqq"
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

// profileText is ws-a's file, holding a value, with recipients that follow the nano's and the
// backup's.
const profileText = `[providers.host]
type = "age"

[providers.host.recipients]
nano = "age1yubikey1qnano"
backup = "age1qbackup"
%s
[secrets]
A1 = { provider = "host", value = "` + sealed + `" }
`

// holding is the repository's files once key is ws-a's recipient in its profile, and each of more a
// recipient of fnox.toml, as "label = key" lines.
func holding(key string, more ...string) map[string]string {
	return map[string]string{
		secrets.SharedFile:          sprintf(startText, strings.Join(append(more, ""), "\n")),
		secrets.ProfileFile("ws-a"): sprintf(profileText, "ws-a = \""+key+"\"\n"),
	}
}

func sprintf(format, arg string) string { return strings.Replace(format, "%s", arg, 1) }

// addMac is a Mac whose known_hosts holds the lines of known, and whose secrets repository holds
// files.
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

// labSecretsKey is what lab's setup leaves: its secrets key and its agent's deploy key.
var labSecretsKey = secrets.Key{Recipient: hostRecipient, DeployKey: labDeploy}

// add runs the add of labSecretsKey as hostname on mac, and gives what it said.
func add(mac *secretstest.Mac, hostname string) (out string, err error) {
	var buf bytes.Buffer
	err = hostKeysOn(mac, &buf).Add(context.Background(), "lab", hostname, labSecretsKey)
	return buf.String(), err
}

// deploy runs Deploy of labDeploy as hostname on a clone of mac's repository, and gives what it
// said and its lines by hand.
func deploy(t *testing.T, h secrets.HostKeys, mac *secretstest.Mac, hostname string) (byHand []string, err error) {
	t.Helper()
	ctx := context.Background()
	c, err := secrets.OpenTree(ctx, mac, h.Getenv, h.KeyFile)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close(ctx)
	return h.Deploy(ctx, c, hostname, labDeploy)
}

func callAt(calls []string, part string) int {
	return slices.IndexFunc(calls, func(c string) bool { return strings.Contains(c, part) })
}

// Add needs no admin rights of gh's: it lists no deploy key.
func TestAddRunsGitGhAndFnoxInOrder(t *testing.T) {
	t.Parallel()
	mac := addMac(map[string]string{secrets.SharedFile: sprintf(startText, "")}, labKnown)
	out, err := add(mac, "ws-a")
	if err != nil {
		t.Fatalf("Add: %v", err)
	}
	at := -1
	for _, part := range []string{" git clone ", secrets.GH + " pr create", secrets.GH + " pr merge"} {
		i := callAt(mac.Calls, part)
		if i <= at {
			t.Fatalf("%q comes at %d, after %d, in\n%q", part, i, at, mac.Calls)
		}
		at = i
	}
	if callAt(mac.Calls, deployKeysLine) >= 0 {
		t.Errorf("Add listed the deploy keys: %q", mac.Calls)
	}
	want := secrets.Change{Topic: "add-ws-a", Title: "chore: add the secrets key of ws-a",
		Body: "Added by ws macos secrets add lab.", Files: []string{"fnox.ws-a.toml"}}
	landed := mac.Landed()
	if len(landed) != 1 || landed[0].Topic != want.Topic || landed[0].Title != want.Title ||
		landed[0].Body != want.Body || !slices.Equal(landed[0].Files, want.Files) {
		t.Errorf("Add landed %+v, want %+v", landed, want)
	}
	if fnoxed := mac.Fnoxed(); len(fnoxed) != 0 || mac.Files()[secrets.SharedFile] != sprintf(startText, "") {
		t.Errorf("Add ran fnox %q, want none: fnox.toml stays, and the new profile holds no value", fnoxed)
	}
	if !strings.Contains(mac.Files()["fnox.ws-a.toml"], hostRecipient) || !strings.Contains(out, secretstest.Pull) {
		t.Errorf("Add left the profile %q and said %q, want the secrets key there and the link", mac.Files(), out)
	}
}

func TestAddOpensNoPullRequestWhereNothingChanged(t *testing.T) {
	t.Parallel()
	mac := addMac(holding(hostRecipient), labKnown)
	out, err := add(mac, "ws-a")
	if err != nil || !strings.Contains(out, "the secrets already hold the secrets key of ws-a") {
		t.Fatalf("Add of a key in place: %v, said %q", err, out)
	}
	if len(mac.Fnoxed()) != 0 || len(mac.Landed()) != 0 {
		t.Errorf("Add of a key in place ran fnox or landed: %q", mac.Calls)
	}
}

func TestAddReplacesARebuiltHostsSecretsKey(t *testing.T) {
	t.Parallel()
	mac := addMac(holding(olderRecipient), labKnown)
	if _, err := add(mac, "ws-a"); err != nil {
		t.Fatalf("Add of a rebuilt server: %v", err)
	}
	want := [][]string{{"-P", "ws-a", "reencrypt", "-p", "host", "-f"}}
	if !slices.EqualFunc(mac.Fnoxed(), want, slices.Equal) {
		t.Errorf("Add ran fnox %q, want %q", mac.Fnoxed(), want)
	}
	if files := mac.Files(); strings.Contains(files["fnox.toml"]+files["fnox.ws-a.toml"], olderRecipient) {
		t.Errorf("the older secrets key stays in %q", files)
	}
}

func TestDeployReplacesARebuiltHostsDeployKey(t *testing.T) {
	t.Parallel()
	mac := addMac(holding(hostRecipient), labKnown)
	mac.Keys = []secrets.DeployKey{{ID: 7, Title: "ws-a", Key: olderDeploy, ReadOnly: true}}
	if _, err := deploy(t, hostKeysOn(mac, io.Discard), mac, "ws-a"); err != nil {
		t.Fatalf("Deploy of a rebuilt server: %v", err)
	}
	deleted, posted := callAt(mac.Calls, secrets.GH+" api -X DELETE repos/o/n/keys/7"), callAt(mac.Calls, postKey)
	if deleted < 0 || posted < deleted {
		t.Errorf("the older deploy key goes at %d, the new one comes at %d, want that order", deleted, posted)
	}
	if len(mac.Fnoxed()) != 0 || len(mac.Landed()) != 0 {
		t.Errorf("Deploy ran fnox or landed: %q", mac.Calls)
	}
}

func TestDeployChangesNothingWhereTheKeyStands(t *testing.T) {
	t.Parallel()
	mac := addMac(holding(hostRecipient), labKnown)
	mac.Keys = []secrets.DeployKey{{ID: 5, Title: "ws-a", Key: labDeploy, ReadOnly: true}}
	if _, err := deploy(t, hostKeysOn(mac, io.Discard), mac, "ws-a"); err != nil || callAt(mac.Calls, " -X ") >= 0 {
		t.Errorf("Deploy of the key in place: %v, calls %q", err, mac.Calls)
	}
}

// The user compares a secrets key that the label lacks, before the Nano's touch; a no changes
// nothing.
func TestAddAsksBeforeANewSecretsKeyGoesIn(t *testing.T) {
	t.Parallel()
	for _, answer := range []error{nil, errNo} {
		mac := addMac(map[string]string{secrets.SharedFile: sprintf(startText, "")}, labKnown)
		asked, err := addAnswering(t, mac, answer)
		want := secrets.Taking{Label: "ws-a", Key: labSecretsKey, New: true}
		if len(asked) != 1 || !reflect.DeepEqual(asked[0], want) || !errors.Is(err, answer) {
			t.Errorf("answer %v: showed %+v, Add gives %v; want %+v once", answer, asked, err, want)
		}
		if answer != nil && (len(mac.Fnoxed()) > 0 || len(mac.Landed()) > 0) {
			t.Errorf("a no still ran fnox or landed: %q", mac.Calls)
		}
	}
	mac := addMac(holding(hostRecipient), labKnown)
	if asked, err := addAnswering(t, mac, errNo); err != nil || len(asked) != 0 {
		t.Errorf("Add of a secrets key in place asks %+v: %v", asked, err)
	}
}

// lab comes back as ws-b with labKey, whose profile add made. ws-a's olderKey stays in the secrets, which known_hosts
// lacks, and the other key is in known_hosts, so that it stays out of the list.
func TestDeployListsTheKeysThatKnownHostsLacks(t *testing.T) {
	t.Parallel()
	files := holding(olderKey, "ws-c = \""+otherKey+"\"")
	files[secrets.ProfileFile("ws-b")] = sprintf(profileText, "ws-b = \""+hostRecipient+"\"\n")
	mac := addMac(files, "ws "+otherKey+"\n"+labKnown)
	mac.Keys = []secrets.DeployKey{{ID: 7, Title: "ws-a", Key: olderKey, ReadOnly: true},
		{ID: 8, Title: "ws-c", Key: otherKey, ReadOnly: true}}
	byHand, err := deploy(t, hostKeysOn(mac, io.Discard), mac, "ws-b")
	if err != nil {
		t.Fatalf("Deploy: %v", err)
	}
	want := "By hand: the secrets hold " + olderKey + " under ws-a, a key of no host in known_hosts: where no " +
		"server holds it now, as after a rebuild, drop it from the secrets' recipients and deploy keys"
	if len(byHand) != 1 || byHand[0] != want {
		t.Errorf("Deploy lists %q, want the one line %q", byHand, want)
	}
}
