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
	devSign     = "ecdsa-sha2-nistp256 AAAAE2VjZHNhLXNoYTItbmlzdHAyNTYDev"
)

func signingMachine(listed string) *effecttest.Machine {
	m := effecttest.NewMachine()
	m.Results[signingList] = effecttest.Result{Out: []byte(listed)}
	for _, title := range []string{"main@hub", "dev@hub"} {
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
	t.Parallel()
	m := signingMachine("3\tlaptop\t" + mainSign + " me@laptop\n")
	added, err := secrets.AddSigningKeys(context.Background(), m, "hub",
		map[string]string{"main": mainSign + " main\n", "dev": devSign + "\n"})
	if err != nil || !slices.Equal(added, []string{"dev@hub"}) {
		t.Fatalf("AddSigningKeys gives %q, %v, want dev@hub alone", added, err)
	}
	if posts := slices.DeleteFunc(slices.Clone(m.Calls), func(c string) bool { return !strings.Contains(c, "POST") }); len(posts) != 1 {
		t.Errorf("posts %q, want one", posts)
	}
}

func TestSigningKeysTitleNamesTheGuestAndTheServer(t *testing.T) {
	t.Parallel()
	m := signingMachine("")
	added, err := secrets.AddSigningKeys(context.Background(), m, "hub", map[string]string{"main": mainSign, "dev": devSign})
	if err != nil || !slices.Equal(added, []string{"dev@hub", "main@hub"}) {
		t.Errorf("AddSigningKeys gives %q, %v, want dev@hub and main@hub", added, err)
	}
}

func TestSigningKeysRefuses(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		guests map[string]string
		set    func(m *effecttest.Machine)
		want   string
	}{
		"a key of another form": {map[string]string{"main": "ssh-ed25519 AAAA"}, nil, "the signing key of main@hub is not"},
		"a list that gh refuses": {map[string]string{"main": mainSign}, func(m *effecttest.Machine) {
			m.Results[signingList] = effecttest.Result{Err: effecttest.ExitError(1)}
		}, ghcli.Refresh},
	} {
		m := signingMachine("")
		if c.set != nil {
			c.set(m)
		}
		if _, err := secrets.AddSigningKeys(context.Background(), m, "hub", c.guests); err == nil ||
			!strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: AddSigningKeys gives %v, want %q", name, err, c.want)
		}
	}
}

// Setup titles a card's signing key by the card's name, which holds no @ as a guest's title does. So a
// removal leaves each card's key, that of a card named as the server too.
func TestDropSigningKeysLeavesTheCards(t *testing.T) {
	t.Parallel()
	m := signingMachine("3\tmain@studio\t" + mainSign + "\n4\tyubikey-5c-nano\tssh-ed25519 AAAANano" +
		"\n5\tstudio\tssh-ed25519 AAAAStudio\n")
	m.Results[secrets.GH+" api --include user"] = effecttest.Result{Out: []byte("HTTP/2.0 200 OK\nX-Oauth-Scopes: admin:ssh_signing_key\n\n{}")}
	m.Results[secrets.GH+" api -X DELETE user/ssh_signing_keys/3"] = effecttest.Result{}
	var out strings.Builder
	if byHand, err := secrets.DropSigningKeys(context.Background(), m, &out, "studio"); err != nil || len(byHand) > 0 {
		t.Fatalf("DropSigningKeys = %q, %v", byHand, err)
	}
	if deletes := slices.DeleteFunc(slices.Clone(m.Calls), func(c string) bool { return !strings.Contains(c, "DELETE") }); !slices.Equal(deletes,
		[]string{"run " + secrets.GH + " api -X DELETE user/ssh_signing_keys/3"}) {
		t.Errorf("deletes = %q; want main@studio's alone", deletes)
	}
}
