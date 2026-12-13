package secrets_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/macos/internal/ghcli"
	"github.com/zadykian/ws/macos/roles/secrets"
)

const (
	signingList = secrets.GH + " api --paginate user/ssh_signing_keys --jq .[] | [.id, .title, .key] | @tsv"
	mainSign    = "ecdsa-sha2-nistp256 AAAAE2VjZHNhLXNoYTItbmlzdHAyNTYMain"
	devSign     = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAADev"
)

func signingMachine(listed string) *effecttest.Machine {
	m := effecttest.NewMachine()
	m.Results[signingList] = effecttest.Result{Out: []byte(listed)}
	for _, title := range []string{"main@box", "dev@box"} {
		key := mainSign
		if strings.HasPrefix(title, "dev") {
			key = devSign
		}
		m.Results[secrets.GH+" api -X POST user/ssh_signing_keys -f title="+title+" -f key="+key] = effecttest.Result{}
	}
	return m
}

// A key compares by its type and base64, so a comment or another title of the same key adds none.
func TestSigningKeysAddsThoseTheAccountLacks(t *testing.T) {
	m := signingMachine("3\tlaptop\t" + mainSign + " me@laptop\n")
	added, err := secrets.AddSigningKeys(context.Background(), m, "box",
		map[string]string{"main": mainSign + " main\n", "dev": devSign + "\n"})
	if err != nil || !slices.Equal(added, []string{"dev@box"}) {
		t.Fatalf("AddSigningKeys gives %q, %v, want dev@box alone", added, err)
	}
	if posts := slices.DeleteFunc(slices.Clone(m.Calls), func(c string) bool { return !strings.Contains(c, "POST") }); len(posts) != 1 {
		t.Errorf("posts %q, want one", posts)
	}
}

func TestSigningKeysTitleNamesTheGuestAndTheServer(t *testing.T) {
	m := signingMachine("")
	added, err := secrets.AddSigningKeys(context.Background(), m, "box", map[string]string{"main": mainSign, "dev": devSign})
	if err != nil || !slices.Equal(added, []string{"dev@box", "main@box"}) {
		t.Errorf("AddSigningKeys gives %q, %v, want dev@box and main@box", added, err)
	}
}

func TestSigningKeysRefuses(t *testing.T) {
	for name, c := range map[string]struct {
		guests map[string]string
		set    func(m *effecttest.Machine)
		want   string
	}{
		"a key of another form": {map[string]string{"main": "ssh-rsa AAAA"}, nil, "the signing key of main@box is not"},
		"a list that gh refuses": {map[string]string{"main": mainSign}, func(m *effecttest.Machine) {
			m.Results[signingList] = effecttest.Result{Err: effecttest.ExitError(1)}
		}, ghcli.Refresh},
	} {
		m := signingMachine("")
		if c.set != nil {
			c.set(m)
		}
		if _, err := secrets.AddSigningKeys(context.Background(), m, "box", c.guests); err == nil ||
			!strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: AddSigningKeys gives %v, want %q", name, err, c.want)
		}
	}
}
