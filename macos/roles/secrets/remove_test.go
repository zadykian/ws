package secrets_test

import (
	"context"
	"io"
	"reflect"
	"slices"
	"testing"

	"github.com/zadykian/ws/macos/roles/secrets"
	"github.com/zadykian/ws/macos/roles/secrets/secretstest"
)

// removeLab runs the removal of lab, whose host is hostname, on a Mac whose repository has the deploy
// keys keys. No server is left to send the new fleet key to.
func removeLab(t *testing.T, hostname string, keys ...secrets.DeployKey) (*secretstest.Mac, error) {
	t.Helper()
	nano := newIdentity(t)
	id, sealed, err := secrets.NewFleet(secrets.PluginAge{}, nano.Recipient().String(), newIdentity(t).Recipient().String())
	if err != nil {
		t.Fatal(err)
	}
	mac := addMac(map[string]string{secrets.FleetFile: string(sealed),
		secrets.SharedFile: sprintf(startText, "fleet = \""+id.Recipient().String()+"\"\n")}, "")
	mac.Keys = keys
	mac.Machine.Files["/h/.config/fnox/age.txt"] = []byte(nano.String() + "\n")
	_, err = hostKeysOn(mac, io.Discard).Remove(context.Background(), secrets.Removal{Server: "lab", Hostname: hostname, Age: openAge{}})
	return mac, err
}

// openAge opens a file by PluginAge, and seals by name as sealAge does.
type openAge struct{ secrets.PluginAge }

func (openAge) Encrypt(plain []byte, to []string) ([]byte, error) {
	return (&sealAge{}).Encrypt(plain, to)
}

// The fleet's new key lands first, and the deploy key goes by its title after it: another's stays.
func TestRemoveLandsANewFleetKeyAndDeletesTheDeployKey(t *testing.T) {
	t.Parallel()
	mac, err := removeLab(t, "ws-a",
		secrets.DeployKey{ID: 5, Title: "ws-a", Key: labDeploy, ReadOnly: true},
		secrets.DeployKey{ID: 6, Title: "ws-b", Key: olderDeploy, ReadOnly: true})
	if err != nil {
		t.Fatalf("Remove: %v", err)
	}
	want := secretstest.Landing{Landing: secrets.Landing{Topic: "remove-lab", Title: "chore: remove lab, with a new fleet key",
		Body: "The fleet's key is new. Removed by ws macos servers remove lab."}, Files: []string{"fnox.toml", "fleet.age"}}
	if landed := mac.Landed(); len(landed) != 1 || !reflect.DeepEqual(landed[0], want) {
		t.Errorf("Remove landed %+v, want %+v alone", landed, want)
	}
	if fnoxed := [][]string{{"reencrypt", "-p", "age", "-f"}}; !slices.EqualFunc(mac.Fnoxed(), fnoxed, slices.Equal) {
		t.Errorf("Remove ran fnox %q, want %q", mac.Fnoxed(), fnoxed)
	}
	merged, deleted := callAt(mac.Calls, " pr merge "), callAt(mac.Calls, "-X DELETE repos/o/n/keys/5")
	if deleted < merged || callAt(mac.Calls, "keys/6") >= 0 {
		t.Errorf("Remove must delete ws-a's deploy key alone, after the merge: %q", mac.Calls)
	}
}

// A hostname that ws refuses titles no host's deploy key.
func TestRemoveRefusesAHostnameOfNoHost(t *testing.T) {
	t.Parallel()
	for _, hostname := range []string{"nano", "backup", "ws.lan"} {
		mac, err := removeLab(t, hostname)
		if err == nil || len(mac.Landed()) != 0 || callAt(mac.Calls, " -X DELETE ") >= 0 {
			t.Errorf("Remove of %q = %v, landed %v, calls %q: want a refusal and no change", hostname, err,
				mac.Landed(), mac.Calls)
		}
	}
}
