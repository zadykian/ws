package secrets_test

import (
	"bytes"
	"context"
	"io"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/macos/roles/secrets"
	"github.com/zadykian/ws/macos/roles/secrets/secretstest"
)

// removeLab runs the removal of lab, whose host is hostname, on mac, and gives what it said. No
// server is left to send the new fleet key to.
func removeLab(t *testing.T, files map[string]string, hostname string, keys ...secrets.DeployKey) (*secretstest.Mac, string, error) {
	t.Helper()
	nano := newIdentity(t)
	id, sealed, err := secrets.NewFleet(secrets.PluginAge{}, nano.Recipient().String(), newIdentity(t).Recipient().String())
	if err != nil {
		t.Fatal(err)
	}
	files[secrets.FleetFile] = string(sealed)
	files[secrets.SharedFile] = strings.Replace(files[secrets.SharedFile], "backup = \"age1qbackup\"\n",
		"backup = \"age1qbackup\"\nfleet = \""+id.Recipient().String()+"\"\n", 1)
	mac := addMac(files, "")
	mac.Keys = keys
	mac.Machine.Files["/h/.config/fnox/age.txt"] = []byte(nano.String() + "\n")
	var buf bytes.Buffer
	_, err = hostKeysOn(mac, &buf).Remove(context.Background(), secrets.Removal{Server: "lab", Hostname: hostname, Age: openAge{}})
	return mac, buf.String(), err
}

// openAge opens a file by PluginAge, and seals by name as sealAge does.
type openAge struct{ secrets.PluginAge }

func (openAge) Encrypt(plain []byte, to []string) ([]byte, error) {
	return (&sealAge{}).Encrypt(plain, to)
}

// The label goes whatever key it holds, as a changed secrets key matches no key, in the one change
// that brings the new fleet key. The deploy key goes by its title, after it: another's stays.
func TestRemoveLandsTheLabelAndANewFleetKeyTogether(t *testing.T) {
	t.Parallel()
	mac, _, err := removeLab(t, holding(olderRecipient), "ws-a",
		secrets.DeployKey{ID: 5, Title: "ws-a", Key: labDeploy, ReadOnly: true},
		secrets.DeployKey{ID: 6, Title: "ws-b", Key: olderDeploy, ReadOnly: true})
	if err != nil {
		t.Fatalf("Remove: %v", err)
	}
	want := secretstest.Landing{Landing: secrets.Landing{Topic: "remove-lab", Title: "chore: remove lab, with a new fleet key",
		Body: "The label ws-a is out, and the fleet's key is new. Removed by ws macos servers remove lab."},
		Files: []string{"fnox.toml", "fleet.age", "fnox.ws-a.toml"}}
	if landed := mac.Landed(); len(landed) != 1 || !reflect.DeepEqual(landed[0], want) {
		t.Errorf("Remove landed %+v, want %+v alone", landed, want)
	}
	merged, deleted := callAt(mac.Calls, " pr merge "), callAt(mac.Calls, "-X DELETE repos/o/n/keys/5")
	if deleted < merged || callAt(mac.Calls, "keys/6") >= 0 {
		t.Errorf("Remove must delete ws-a's deploy key alone, after the merge: %q", mac.Calls)
	}
	if files := mac.Files(); strings.Contains(files["fnox.toml"]+files["fnox.ws-a.toml"], olderRecipient) {
		t.Errorf("Remove left the secrets key in %q", files)
	}
}

// A rerun after the change landed and the deletion failed has no label left. It still deletes the
// deploy key and makes a new fleet key, as nothing tells it that the host lost the last one.
func TestRemoveWithNoLabelStillDeletesTheDeployKey(t *testing.T) {
	t.Parallel()
	mac, out, err := removeLab(t, map[string]string{secrets.SharedFile: sprintf(startText, "")}, "ws-a",
		secrets.DeployKey{ID: 5, Title: "ws-a", Key: labDeploy, ReadOnly: true})
	if err != nil || !strings.Contains(out, "the secrets' recipients hold no secrets key of lab") {
		t.Fatalf("Remove of no label: %v, said %q", err, out)
	}
	landed := mac.Landed()
	if callAt(mac.Calls, "-X DELETE repos/o/n/keys/5") < 0 || len(landed) != 1 ||
		!slices.Equal(landed[0].Files, []string{"fnox.toml", "fleet.age"}) {
		t.Errorf("Remove of no label landed %+v and ran %q, want the new fleet key and the deploy key gone", landed, mac.Calls)
	}
}

// No hostname of a profile, the Nano's and the backup's labels among them, names a label to drop.
func TestRemoveRefusesALabelOfNoHost(t *testing.T) {
	t.Parallel()
	for _, hostname := range []string{"nano", "backup", "ws.lan"} {
		mac, _, err := removeLab(t, holding(hostRecipient), hostname)
		if err == nil || len(mac.Landed()) != 0 || callAt(mac.Calls, " -X DELETE ") >= 0 {
			t.Errorf("Remove of %q = %v, landed %v, calls %q: want a refusal and no change", hostname, err,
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
