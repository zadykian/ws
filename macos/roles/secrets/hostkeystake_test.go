package secrets_test

import (
	"context"
	"errors"
	"io"
	"reflect"
	"testing"

	"github.com/zadykian/ws/macos/roles/secrets"
	"github.com/zadykian/ws/macos/roles/secrets/secretstest"
)

// errNo is the user's no.
var errNo = errors.New("no")

// addAnswering runs the add of labSecretsKey as ws-a on mac, whose Confirm gives answer, and gives what
// Confirm was shown each time it asked, and Add's error.
func addAnswering(t *testing.T, mac *secretstest.Mac, answer error) ([]secrets.Taking, error) {
	var asked []secrets.Taking
	h := hostKeysOn(mac, io.Discard)
	h.Confirm = func(_ context.Context, taking secrets.Taking) error {
		if len(mac.Fnoxed()) > 0 {
			t.Error("Confirm runs after fnox")
		}
		asked = append(asked, taking)
		return answer
	}
	_, err := h.Add(context.Background(), "lab", "ws-a", labSecretsKey)
	return asked, err
}

// Add shows what it takes from other hosts before fnox, and a no keeps each of them whole.
func TestAddAsksBeforeItTakesFromAnotherHost(t *testing.T) {
	inWsB := map[string]string{
		secrets.SharedFile:          sprintf(startText, "ws-b = \""+hostRecipient+"\"\n"),
		secrets.ProfileFile("ws-b"): sprintf(profileText, "ws-b = \""+hostRecipient+"\"\n"),
	}
	older := secrets.DeployKey{ID: 7, Title: "ws-a", Key: olderDeploy, ReadOnly: true}
	underWsB := secrets.DeployKey{ID: 8, Title: "ws-b", Key: labDeploy, ReadOnly: true}
	both := []string{secrets.SharedFile, secrets.ProfileFile("ws-a")}
	for _, c := range []struct {
		name  string
		files map[string]string
		keys  []secrets.DeployKey
		want  secrets.Taking
	}{
		{"a label that holds another secrets key and deploy key", holding(olderRecipient), []secrets.DeployKey{older},
			secrets.Taking{Label: "ws-a", Key: labSecretsKey, New: true,
				SecretsKeys: []secrets.Leaving{{Label: "ws-a", Recipient: olderRecipient, Files: both}},
				DeployKeys:  []secrets.DeployKey{older}}},
		{"the secrets key and deploy key under another label", inWsB, []secrets.DeployKey{underWsB},
			secrets.Taking{Label: "ws-a", Key: labSecretsKey, New: true,
				SecretsKeys: []secrets.Leaving{{Label: "ws-b", Recipient: hostRecipient,
					Files: []string{secrets.SharedFile, secrets.ProfileFile("ws-b")}}},
				DeployKeys: []secrets.DeployKey{underWsB}}},
		{"a deploy key of another key alone", holding(hostRecipient), []secrets.DeployKey{older},
			secrets.Taking{Label: "ws-a", Key: labSecretsKey, DeployKeys: []secrets.DeployKey{older}}},
	} {
		for _, answer := range []error{errNo, nil} {
			mac := addMac(c.files, labKnown)
			mac.Keys = c.keys
			asked, err := addAnswering(t, mac, answer)
			if !errors.Is(err, answer) || len(asked) != 1 || !reflect.DeepEqual(asked[0], c.want) {
				t.Errorf("%s, answer %v: Add gives %v and showed %+v, want %+v", c.name, answer, err, asked, c.want)
			}
			changed := len(mac.Fnoxed()) > 0 || len(mac.Landed()) > 0 || callAt(mac.Calls, " -X ") >= 0
			if changed != (answer == nil) {
				t.Errorf("%s, answer %v: fnox, a landing or a deploy key's change ran: %v, in %q", c.name, answer,
					changed, mac.Calls)
			}
		}
	}
}

// The host's own deploy key with write access goes and comes back read-only, which takes from no
// other host. A secrets key in place is compared no more.
func TestAddAsksNothingWhereItTakesFromNoOtherHost(t *testing.T) {
	mac := addMac(holding(hostRecipient), labKnown)
	mac.Keys = []secrets.DeployKey{{ID: 5, Title: "ws-a", Key: labDeploy}}
	asked, err := addAnswering(t, mac, errNo)
	if err != nil || len(asked) != 0 {
		t.Fatalf("Add of the host's own keys: %v, asked %+v", err, asked)
	}
	if callAt(mac.Calls, " -X DELETE repos/o/n/keys/5") < 0 || callAt(mac.Calls, postKey) < 0 {
		t.Errorf("Add kept the deploy key with write access: %q", mac.Calls)
	}
}
