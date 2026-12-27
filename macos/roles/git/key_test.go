package git_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/step"
	"github.com/zadykian/ws/internal/loginkeys"
	"github.com/zadykian/ws/macos/internal/ghcli"
	"github.com/zadykian/ws/macos/roles/git"
)

const (
	signList = ghcli.GH + " api --paginate user/ssh_signing_keys --jq .[] | [.id, .title, .key] | @tsv"
	addKey   = ghcli.GH + " api -X POST user/ssh_signing_keys -f title="
	nanoKey  = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAANano"
	spareKey = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAASpare"
)

// cardKeys is the two cards' keys on a Mac whose account lists listed as its signing keys.
func cardKeys(listed string) (git.CardKeys, *effecttest.Machine) {
	m := effecttest.NewMachine()
	m.Results[signList] = effecttest.Result{Out: []byte(listed)}
	m.Results[addKey+"nano -f key="+nanoKey] = effecttest.Result{}
	m.Results[addKey+"spare -f key="+spareKey] = effecttest.Result{}
	return git.CardKeys{M: m, Cards: loginkeys.List{{Name: "nano", Line: nanoKey, Card: true}, {Name: "spare", Line: spareKey, Card: true}}}, m
}

// Each card's key that the account lacks goes up, titled by its card. No key is deleted, be it a
// retired card's, a guest's or another of a card's title.
func TestCardKeysAddWhatTheAccountLacks(t *testing.T) {
	t.Parallel()
	const others = "4\told-card\tssh-ed25519 AAAAOld\n5\tnano\tssh-ed25519 AAAAFirst\n6\tmain@srv\tssh-ed25519 AAAAGuest\n"
	for name, c := range map[string]struct {
		listed string
		want   []string
	}{
		"neither held":           {others, []string{"nano", "spare"}},
		"one held":               {others + "7\tnano\t" + nanoKey + "\n", []string{"spare"}},
		"both, under any title":  {"7\tby hand\t" + nanoKey + " me@studio\n8\tspare\t" + spareKey + "\n", nil},
		"an account with no key": {"", []string{"nano", "spare"}},
	} {
		keys, m := cardKeys(c.listed)
		changes, err := keys.Plan(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		var lines, wantLines []string
		wantCalls := []string{"run " + signList}
		for _, change := range changes {
			lines = append(lines, step.Headline(change))
			if err := change.Apply(t.Context()); err != nil {
				t.Fatal(err)
			}
		}
		for _, card := range c.want {
			wantLines = append(wantLines, "would add the key of the card "+card+" to GitHub as a signing key")
			wantCalls = append(wantCalls, "run "+addKey+card+" -f key="+map[string]string{"nano": nanoKey, "spare": spareKey}[card])
		}
		if !slices.Equal(lines, wantLines) || !slices.Equal(m.Calls, wantCalls) {
			t.Errorf("%s: changes = %q, calls = %q; want %q and %q", name, lines, m.Calls, wantLines, wantCalls)
		}
	}
}

// GitHub refuses a key that the account holds, so two names of one key are one upload.
func TestCardKeysAddAKeyOfTwoNamesOnce(t *testing.T) {
	t.Parallel()
	keys, _ := cardKeys("")
	keys.Cards[1].Line = nanoKey
	if changes, err := keys.Plan(t.Context()); err != nil || len(changes) != 1 {
		t.Errorf("plan = %v, %v; want one upload", changes, err)
	}
}

func TestCardKeysFailWithNoAnswerFromGitHub(t *testing.T) {
	t.Parallel()
	keys, m := cardKeys("")
	m.Results[signList] = effecttest.Result{Err: errors.New("exit status 1")}
	if _, err := keys.Plan(t.Context()); err == nil || !strings.Contains(err.Error(), "once GitHub answers") {
		t.Errorf("plan = %v; want one that says to run setup again", err)
	}
}
