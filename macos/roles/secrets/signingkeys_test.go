package secrets_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"io"
	"slices"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/macos/internal/ghcli"
	"github.com/zadykian/ws/macos/roles/secrets"
)

const (
	signingList = secrets.GH + " api --paginate user/ssh_signing_keys --jq .[] | [.id, .title, .key] | @tsv"
	mainSign    = "ecdsa-sha2-nistp256 AAAAE2VjZHNhLXNoYTItbmlzdHAyNTYMain"
	devSign     = "ecdsa-sha2-nistp256 AAAAE2VjZHNhLXNoYTItbmlzdHAyNTYDev"
	loginLine   = secrets.GH + " auth status --hostname github.com --active --json hosts"
)

// loginWith is gh's login with scopes.
func loginWith(scopes string) effecttest.Result {
	return effecttest.Result{Out: []byte(`{"hosts":{"github.com":[{"state":"success","scopes":"` + scopes + `"}]}}`)}
}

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
	m.Results[loginLine] = loginWith("admin:ssh_signing_key")
	m.Results[secrets.GH+" api -X DELETE user/ssh_signing_keys/3"] = effecttest.Result{}
	var out strings.Builder
	if byHand, err := secrets.DropSigningKeys(context.Background(), m, &out, "studio", nil, nil); err != nil || len(byHand) > 0 {
		t.Fatalf("DropSigningKeys = %q, %v", byHand, err)
	}
	if deletes := slices.DeleteFunc(slices.Clone(m.Calls), func(c string) bool { return !strings.Contains(c, "DELETE") }); !slices.Equal(deletes,
		[]string{"run " + secrets.GH + " api -X DELETE user/ssh_signing_keys/3"}) {
		t.Errorf("deletes = %q; want main@studio's alone", deletes)
	}
}

// publicKey is a new P-256 key's public line.
func publicKey(t *testing.T) (line, fingerprint string) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	pub, err := ssh.NewPublicKey(&key.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	return string(ssh.MarshalAuthorizedKey(pub)), ssh.FingerprintSHA256(pub)
}

// A guest's old key and its present one share a title, so the fingerprint that GitHub's page shows
// tells the one to delete. A gh that does not tell its scopes names it too, and why.
func TestDropSigningKeysNamesAnOldKeyByItsFingerprint(t *testing.T) {
	t.Parallel()
	old, oldPrint := publicKey(t)
	present, _ := publicKey(t)
	want := "By hand: delete the signing key main@hub " + oldPrint + " at https://github.com/settings/keys"
	for why, login := range map[string]effecttest.Result{
		"gh's login lacks admin:ssh_signing_key": loginWith(""),
		"gh auth status: exit status 1":          {Err: effecttest.ExitError(1)},
	} {
		m := signingMachine("3\tmain@hub\t" + old + "4\tmain@hub\t" + present)
		m.Results[loginLine] = login
		var out strings.Builder
		byHand, err := secrets.DropSigningKeys(context.Background(), m, &out, "hub", map[string]string{"main": present + " main\n"}, nil)
		if err != nil || !slices.Equal(byHand, []string{want}) || !strings.Contains(out.String(), why) {
			t.Errorf("DropSigningKeys = %q, %v, after %q; want %q after %q", byHand, err, &out, want, why)
		}
	}
}

// Where gh lists none, the line names the keys to keep, which share their titles with the old ones.
func TestDropSigningKeysOfNoListNamesWhatStays(t *testing.T) {
	t.Parallel()
	m := signingMachine("")
	m.Results[signingList] = effecttest.Result{Err: effecttest.ExitError(1)}
	dev, devPrint := publicKey(t)
	main, mainPrint := publicKey(t)
	byHand, err := secrets.DropSigningKeys(context.Background(), m, io.Discard, "hub", map[string]string{"main": main, "dev": dev}, nil)
	want := "By hand: delete each signing key titled GUEST@hub but dev@hub " + devPrint + " and main@hub " + mainPrint +
		" at https://github.com/settings/keys"
	if err != nil || !slices.Equal(byHand, []string{want}) {
		t.Errorf("DropSigningKeys = %q, %v, want %q", byHand, err, want)
	}
}

// bounded fails the test at a call that no deadline ends.
type bounded struct {
	*effecttest.Machine
	t *testing.T
}

func (m bounded) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	if _, ok := ctx.Deadline(); !ok {
		m.t.Errorf("%s %q has no deadline", name, args)
	}
	return m.Machine.Run(ctx, name, args...)
}

// Enroll waits on these calls before its last lines, under a context that nothing ends.
func TestDropSigningKeysBoundsEachCallOfGh(t *testing.T) {
	t.Parallel()
	m := signingMachine("3\tmain@hub\t" + mainSign + "\n")
	m.Results[loginLine] = loginWith("admin:ssh_signing_key")
	m.Results[secrets.GH+" api -X DELETE user/ssh_signing_keys/3"] = effecttest.Result{}
	if byHand, err := secrets.DropSigningKeys(context.Background(), bounded{m, t}, io.Discard, "hub", nil, nil); err != nil ||
		len(byHand) > 0 || len(m.Calls) != 3 {
		t.Errorf("DropSigningKeys = %q, %v, calls %q; want the list, the login and the delete", byHand, err, m.Calls)
	}
}
