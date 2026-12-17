package secrets_test

import (
	"bytes"
	"context"
	"io"
	"strings"
	"testing"

	"github.com/zadykian/ws/macos/roles/secrets"
	"github.com/zadykian/ws/macos/roles/secrets/secretstest"
)

// dropHost runs the drop of hostname as lab on mac, and gives what it said.
func dropHost(mac *secretstest.Mac, hostname string) (out string, err error) {
	var buf bytes.Buffer
	err = hostKeysOn(mac, &buf).DropHost(context.Background(), "lab", hostname)
	return buf.String(), err
}

// A host's label goes whatever key it holds, as a changed secrets key matches no key. Its deploy
// key goes by the title: another's stays.
func TestDropHostTakesTheLabelAndTheDeployKeyOfItsTitle(t *testing.T) {
	t.Parallel()
	mac := addMac(holding(olderRecipient), "")
	mac.Keys = []secrets.DeployKey{{ID: 5, Title: "ws-a", Key: labDeploy, ReadOnly: true},
		{ID: 6, Title: "ws-b", Key: olderDeploy, ReadOnly: true}}
	if _, err := dropHost(mac, "ws-a"); err != nil {
		t.Fatalf("DropHost: %v", err)
	}
	if landed := mac.Landed(); len(landed) != 1 || landed[0].Title != "chore: remove the secrets key of ws-a" {
		t.Errorf("DropHost landed %+v, want the secrets key of ws-a out", landed)
	}
	if callAt(mac.Calls, "-X DELETE repos/o/n/keys/5") < 0 || callAt(mac.Calls, "keys/6") >= 0 {
		t.Errorf("DropHost must delete ws-a's deploy key alone: %q", mac.Calls)
	}
	if files := mac.Files(); strings.Contains(files["fnox.toml"]+files["fnox.ws-a.toml"], olderRecipient) {
		t.Errorf("DropHost left the secrets key in %q", files)
	}
}

// A rerun after the change landed and the deletion failed has no label left, and still deletes.
func TestDropHostWithNoLabelStillDeletesTheDeployKey(t *testing.T) {
	t.Parallel()
	mac := addMac(map[string]string{secrets.SharedFile: sprintf(startText, "")}, "")
	mac.Keys = []secrets.DeployKey{{ID: 5, Title: "ws-a", Key: labDeploy, ReadOnly: true}}
	out, err := dropHost(mac, "ws-a")
	if err != nil || !strings.Contains(out, "the secrets' recipients hold no secrets key of lab") {
		t.Fatalf("DropHost of no label: %v, said %q", err, out)
	}
	if callAt(mac.Calls, "-X DELETE repos/o/n/keys/5") < 0 || len(mac.Landed()) != 0 {
		t.Errorf("DropHost of no label must delete the deploy key and land nothing: %q", mac.Calls)
	}
}

// No hostname of a profile, the Nano's and the backup's labels among them, names a label to drop.
func TestDropHostRefusesALabelOfNoHost(t *testing.T) {
	t.Parallel()
	for _, hostname := range []string{"nano", "backup", "ws.lan", ""} {
		mac := addMac(holding(hostRecipient), "")
		if _, err := dropHost(mac, hostname); err == nil || len(mac.Landed()) != 0 || callAt(mac.Calls, " -X DELETE ") >= 0 {
			t.Errorf("DropHost(%q) = %v, landed %v, calls %q: want a refusal and no change", hostname, err,
				mac.Landed(), mac.Calls)
		}
	}
}

// lab comes back as ws-b, whose profile add made. ws-a's older secrets key, whose agent's key went,
// is a stray; ws-b's new pair is none.
func TestDeployListsAKeyOfNoDeployKey(t *testing.T) {
	t.Parallel()
	files := holding(olderRecipient)
	files[secrets.ProfileFile("ws-b")] = sprintf(profileText, "ws-b = \""+hostRecipient+"\"\n")
	mac := addMac(files, "")
	byHand, err := deploy(t, hostKeysOn(mac, io.Discard), mac, "ws-b")
	if err != nil {
		t.Fatalf("Deploy: %v", err)
	}
	want := "By hand: the secrets hold " + olderRecipient + " under ws-a, a secrets key whose label titles no deploy " +
		"key: where no server holds it now, as after a rebuild, drop it from the secrets' recipients and deploy keys"
	if len(byHand) != 1 || byHand[0] != want {
		t.Errorf("Deploy lists %q, want the one line %q", byHand, want)
	}
}
