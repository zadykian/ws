package secrets_test

import (
	"context"
	"io"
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
	labDeploy      = "ecdsa-sha2-nistp256 AAAAE2VjZHNhLXNoYTItbmlzdHAyNTYLab"
	olderDeploy    = "ecdsa-sha2-nistp256 AAAAE2VjZHNhLXNoYTItbmlzdHAyNTYOld"
	olderRecipient = "age1seckeywsaprevqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqq"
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
nano = "age1tag1qnano"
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
nano = "age1tag1qnano"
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

// deploy runs Deploy of labDeploy as hostname in a change of mac's repository.
func deploy(t *testing.T, h secrets.HostKeys, mac *secretstest.Mac, hostname string) error {
	t.Helper()
	ctx := context.Background()
	c, err := secrets.OpenChange(ctx, mac, h.Getenv, h.KeyFile, "")
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close(ctx)
	return h.Deploy(ctx, c, hostname, labDeploy)
}

func callAt(calls []string, part string) int {
	return slices.IndexFunc(calls, func(c string) bool { return strings.Contains(c, part) })
}

func TestDeployReplacesARebuiltHostsDeployKey(t *testing.T) {
	t.Parallel()
	mac := addMac(holding(hostRecipient), labKnown)
	mac.Keys = []secrets.DeployKey{{ID: 7, Title: "ws-a", Key: olderDeploy, ReadOnly: true}}
	if err := deploy(t, hostKeysOn(mac, io.Discard), mac, "ws-a"); err != nil {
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
	if err := deploy(t, hostKeysOn(mac, io.Discard), mac, "ws-a"); err != nil || callAt(mac.Calls, " -X ") >= 0 {
		t.Errorf("Deploy of the key in place: %v, calls %q", err, mac.Calls)
	}
}
