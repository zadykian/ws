package secrets

import (
	"cmp"
	"fmt"
	"slices"
)

// Taking is what an add does to the secrets, which Confirm shows before fnox and before any deploy
// key changes. A host answers ssh's hostname with any name it likes, and its secrets key's
// recipient is public. So an add may take another host's label, which opens that host's profile. It
// may take another label's secrets key too. A rebuilt host's add and a renamed host's rightly do
// so.
type Taking struct {
	// Label is the hostname, which the secrets key goes under.
	Label string
	// Key is the host's secrets key and its agent's deploy key.
	Key Key
	// New tells that the profile's label does not hold the secrets key yet: nothing but the line at
	// the host's console proves it the host's.
	New bool
	// SecretsKeys are the recipients that leave a label, its older secrets key or this one under
	// another.
	SecretsKeys []Leaving
	// DeployKeys are the deploy keys that go and that are not the host's own under its title:
	// another key titled Label, or the host's key under another title.
	DeployKeys []DeployKey
}

// Leaving is a recipient that leaves a label, and the files whose values it then opens no more.
type Leaving struct {
	Label, Recipient string
	Files            []string
}

// due tells whether there is something to ask.
func (t Taking) due() bool { return t.New || len(t.SecretsKeys) > 0 || len(t.DeployKeys) > 0 }

// taking says what setHostKey's edit of f into out, and the deploy keys' plan, take. A recipient
// leaves a file where out's table lacks it under the label that f's held it under.
func taking(f, out Files, hostname string, k Key, keys []DeployKey) (Taking, error) {
	t := Taking{Label: hostname, Key: k}
	var own map[string]string
	if text, ok := f[ProfileFile(hostname)]; ok {
		r, err := Recipients(text, ProfileProvider)
		if err != nil {
			return Taking{}, fmt.Errorf("%s: %w", ProfileFile(hostname), err)
		}
		own = r
	}
	t.New = own[hostname] != k.Recipient
	type held struct{ label, recipient string }
	left := map[held][]string{}
	for _, name := range append([]string{SharedFile}, profileFiles(f)...) {
		provider := ProfileProvider
		if name == SharedFile {
			provider = SharedProvider
		}
		before, err := Recipients(f[name], provider)
		if err != nil {
			return Taking{}, fmt.Errorf("%s: %w", name, err)
		}
		after, err := Recipients(out[name], provider)
		if err != nil {
			return Taking{}, fmt.Errorf("%s: %w", name, err)
		}
		for label, recipient := range before {
			if after[label] != recipient {
				h := held{label, recipient}
				left[h] = append(left[h], name)
			}
		}
	}
	for h, files := range left {
		t.SecretsKeys = append(t.SecretsKeys, Leaving{Label: h.label, Recipient: h.recipient, Files: files})
	}
	slices.SortFunc(t.SecretsKeys, func(a, b Leaving) int {
		return cmp.Or(cmp.Compare(a.Label, b.Label), cmp.Compare(a.Recipient, b.Recipient))
	})
	drop, _ := planDeployKeys(keys, hostname, k.DeployKey)
	for _, d := range drop {
		if d.Title != hostname || d.Key != k.DeployKey {
			t.DeployKeys = append(t.DeployKeys, d)
		}
	}
	return t, nil
}
