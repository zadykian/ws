package secrets_test

import (
	"bytes"
	"slices"
	"testing"

	"github.com/zadykian/ws/macos/roles/secrets"
)

func TestStraysAreTheHostKeysThatKnownHostsLacks(t *testing.T) {
	t.Parallel()
	in := repository()
	for name, text := range in {
		in[name] = bytes.ReplaceAll(text, []byte(hostRecipient), []byte(hostKey))
	}
	f, _, err := secrets.SetHostKey(in, "ws-b", otherRecipient)
	if err != nil {
		t.Fatal(err)
	}
	keys := []secrets.DeployKey{{ID: 1, Title: "ws-x", Key: hostKey, ReadOnly: true},
		{ID: 2, Title: "ws-old", Key: newerKey, ReadOnly: true},
		{ID: 3, Title: "ci", Key: "ssh-rsa AAAAB3NzaC1yc2E", ReadOnly: true},
		{ID: 4, Title: "ws-b", Key: deployKey, ReadOnly: true}}
	strays, err := secrets.Strays(f, keys, map[string]bool{otherHost: true})
	want := []secrets.Stray{{Key: hostKey, Names: []string{"ws-a", "ws-x"}}, {Key: newerKey, Names: []string{"ws-old"}}}
	same := func(a, b secrets.Stray) bool { return a.Key == b.Key && slices.Equal(a.Names, b.Names) }
	if err != nil || !slices.EqualFunc(strays, want, same) {
		t.Errorf("Strays gives %v, %v, want %v", strays, err, want)
	}
	known := map[string]bool{hostKey: true, otherHost: true, newerKey: true}
	if strays, err := secrets.Strays(f, keys, known); err != nil || len(strays) != 0 {
		t.Errorf("Strays where known_hosts holds every key gives %v, %v, want none", strays, err)
	}
}

func TestStraysFailOnATableOfAnotherForm(t *testing.T) {
	t.Parallel()
	f := repository()
	f[secrets.SharedFile] = append(f[secrets.SharedFile], "\n[providers.age.recipients.more]\n"...)
	if _, err := secrets.Strays(f, nil, nil); err == nil {
		t.Error("Strays reads a table that ws cannot")
	}
}

// A secrets key is no deploy key, so a secrets key and its agent's key pair by label and title. A
// deploy key with no profile is no stray. The Nano, the backup and the fleet pair with none.
func TestStraysAreTheSecretsKeysAndDeployKeysOfNoPair(t *testing.T) {
	t.Parallel()
	in := repository()
	in[secrets.SharedFile] = bytes.Replace(in[secrets.SharedFile], []byte("ws-a = "),
		[]byte("fleet = \""+newIdentity(t).Recipient().String()+"\"\nws-a = "), 1)
	f, _, err := secrets.SetHostKey(in, "ws-b", otherRecipient)
	if err != nil {
		t.Fatal(err)
	}
	keys := []secrets.DeployKey{{ID: 1, Title: "ws-a", Key: deployKey, ReadOnly: true},
		{ID: 2, Title: "ws-old", Key: olderDeploy, ReadOnly: true}}
	strays, err := secrets.Strays(f, keys, nil)
	want := []secrets.Stray{{Key: otherRecipient, Names: []string{"ws-b"}}}
	same := func(a, b secrets.Stray) bool { return a.Key == b.Key && slices.Equal(a.Names, b.Names) }
	if err != nil || !slices.EqualFunc(strays, want, same) {
		t.Errorf("Strays gives %v, %v, want %v", strays, err, want)
	}
}
