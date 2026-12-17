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

var errNo = errors.New("no")

// addAnswering runs the add of labSecretsKey as ws-a on mac, whose Confirm gives answer, and gives
// what Confirm was shown each time it asked, and Add's error.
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
	err := h.Add(context.Background(), "lab", "ws-a", labSecretsKey)
	return asked, err
}

// Add shows what it takes from other hosts before fnox, and a no keeps each of them whole.
func TestAddAsksBeforeItTakesFromAnotherHost(t *testing.T) {
	t.Parallel()
	inWsB := map[string]string{
		secrets.SharedFile:          sprintf(startText, ""),
		secrets.ProfileFile("ws-b"): sprintf(profileText, "ws-b = \""+hostRecipient+"\"\n"),
	}
	for _, c := range []struct {
		name  string
		files map[string]string
		want  secrets.Taking
	}{
		{"a label that holds another secrets key", holding(olderRecipient),
			secrets.Taking{Label: "ws-a", Key: labSecretsKey, New: true,
				SecretsKeys: []secrets.Leaving{{Label: "ws-a", Recipient: olderRecipient, Files: []string{secrets.ProfileFile("ws-a")}}}}},
		{"the secrets key under another label", inWsB,
			secrets.Taking{Label: "ws-a", Key: labSecretsKey, New: true,
				SecretsKeys: []secrets.Leaving{{Label: "ws-b", Recipient: hostRecipient,
					Files: []string{secrets.ProfileFile("ws-b")}}}}},
	} {
		for _, answer := range []error{errNo, nil} {
			mac := addMac(c.files, labKnown)
			asked, err := addAnswering(t, mac, answer)
			if !errors.Is(err, answer) || len(asked) != 1 || !reflect.DeepEqual(asked[0], c.want) {
				t.Errorf("%s, answer %v: Add gives %v and showed %+v, want %+v", c.name, answer, err, asked, c.want)
			}
			if changed := len(mac.Fnoxed()) > 0 || len(mac.Landed()) > 0; changed != (answer == nil) {
				t.Errorf("%s, answer %v: fnox or a landing ran: %v, in %q", c.name, answer, changed, mac.Calls)
			}
		}
	}
}

// deployAnswering runs Deploy of labDeploy as ws-a on mac, whose Confirm gives answer, and gives
// what Confirm was shown each time it asked, and Deploy's error.
func deployAnswering(t *testing.T, mac *secretstest.Mac, answer error) ([]secrets.Taking, error) {
	var asked []secrets.Taking
	h := hostKeysOn(mac, io.Discard)
	h.Confirm = func(_ context.Context, taking secrets.Taking) error {
		if callAt(mac.Calls, " -X ") >= 0 {
			t.Error("Confirm runs after a deploy key changed")
		}
		asked = append(asked, taking)
		return answer
	}
	_, err := deploy(t, h, mac, "ws-a")
	return asked, err
}

// Deploy shows the deploy keys that it takes from other hosts before any changes, and a no keeps
// each of them.
func TestDeployAsksBeforeItTakesFromAnotherHost(t *testing.T) {
	t.Parallel()
	older := secrets.DeployKey{ID: 7, Title: "ws-a", Key: olderDeploy, ReadOnly: true}
	underWsB := secrets.DeployKey{ID: 8, Title: "ws-b", Key: labDeploy, ReadOnly: true}
	for name, key := range map[string]secrets.DeployKey{"another key under the title": older, "the key under another title": underWsB} {
		for _, answer := range []error{errNo, nil} {
			mac := addMac(holding(hostRecipient), labKnown)
			mac.Keys = []secrets.DeployKey{key}
			asked, err := deployAnswering(t, mac, answer)
			want := secrets.Taking{Label: "ws-a", Key: secrets.Key{DeployKey: labDeploy}, DeployKeys: []secrets.DeployKey{key}}
			if !errors.Is(err, answer) || len(asked) != 1 || !reflect.DeepEqual(asked[0], want) {
				t.Errorf("%s, answer %v: Deploy gives %v and showed %+v, want %+v", name, answer, err, asked, want)
			}
			if changed := callAt(mac.Calls, " -X ") >= 0; changed != (answer == nil) {
				t.Errorf("%s, answer %v: a deploy key changed: %v, in %q", name, answer, changed, mac.Calls)
			}
		}
	}
}

// The host's own deploy key with write access goes and comes back read-only, which takes from no
// other host.
func TestDeployAsksNothingWhereItTakesFromNoOtherHost(t *testing.T) {
	t.Parallel()
	mac := addMac(holding(hostRecipient), labKnown)
	mac.Keys = []secrets.DeployKey{{ID: 5, Title: "ws-a", Key: labDeploy}}
	asked, err := deployAnswering(t, mac, errNo)
	if err != nil || len(asked) != 0 {
		t.Fatalf("Deploy of the host's own key: %v, asked %+v", err, asked)
	}
	if callAt(mac.Calls, " -X DELETE repos/o/n/keys/5") < 0 || callAt(mac.Calls, postKey) < 0 {
		t.Errorf("Deploy kept the deploy key with write access: %q", mac.Calls)
	}
}
