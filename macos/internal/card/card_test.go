package card_test

import (
	"context"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/internal/loginkeys"
	"github.com/zadykian/ws/macos/internal/card"
)

const (
	nano  = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIDdikQM808YDkmYW0ObQgHb3xHScXeiC3U0uqhOqJz2I"
	spare = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAICH5pNfWuuxyJlL78uxP6bArxz974NMiWW7FRsuSz1d3"
)

func read(value string) (loginkeys.List, error) {
	return card.Read(func(name string) string { return map[string]string{"WS_KEYS": value}[name] })
}

func TestReadTakesTheCardsOfTheEnvironmentsKeys(t *testing.T) {
	t.Parallel()
	got, err := read(`[{name: nano, key: "` + nano + ` cardno:1", card: true}, {name: ipad, key: "` + spare + ` rex"}, ` +
		`{name: spare, key: "` + spare + `", card: true}]`)
	want := loginkeys.List{{Name: "nano", Line: nano, Card: true}, {Name: "spare", Line: spare, Card: true}}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("Read = %v, %v; want %v", got, err, want)
	}
}

// ws's own list holds a card, so a Mac that sets nothing logs in by it.
func TestReadWithNoneTakesWssOwnCards(t *testing.T) {
	t.Parallel()
	for _, value := range []string{"", "null", "~"} {
		got, err := read(value)
		if err != nil || len(got) == 0 || slices.ContainsFunc(got, func(k loginkeys.Key) bool {
			return !k.Card
		}) {
			t.Errorf("Read of %q = %v, %v; want ws's own cards alone", value, got, err)
		}
	}
}

func TestReadRefusesAListWithNoCardAndABadOne(t *testing.T) {
	t.Parallel()
	for value, want := range map[string]string{
		`[{name: ipad, key: "` + nano + `"}]`:             "holds no key with card: true",
		`[{name: nano, key: "` + nano + `", crad: true}]`: "crad",
		`[{name: nano, key: "none", card: true}]`:         "WS_KEYS, key nano",
		`[]`: "or leave WS_KEYS out for ws's own keys",
		`[{`: "the environment's WS_KEYS is refused",
	} {
		if got, err := read(value); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("Read of %q = %v, %v; want an error with %q", value, got, err, want)
		}
	}
}

// listed is Listed of the cards nano and spare on an agent that answers ssh-add -L by result.
func listed(t *testing.T, result effecttest.Result) (loginkeys.Key, error) {
	m := effecttest.NewMachine()
	m.Results["env SSH_AUTH_SOCK=/h/.gnupg/S.gpg-agent.ssh ssh-add -L"] = result
	return card.Listed(t.Context(), m, "/h", loginkeys.List{{Name: "nano", Line: nano, Card: true}, {Name: "spare", Line: spare, Card: true}})
}

// Any one card serves, by its key alone: gpg's comment is the serial. The list's order chooses
// among several.
func TestListedTakesTheFirstCardOfTheAgents(t *testing.T) {
	t.Parallel()
	for out, want := range map[string]string{
		spare + " cardno:000 1\n":                                  "spare",
		"ssh-ed25519 AAAAother x\n" + spare + " x\n" + nano + "\n": "nano",
	} {
		if got, err := listed(t, effecttest.Result{Out: []byte(out)}); err != nil || got.Name != want {
			t.Errorf("Listed of %q = %v, %v; want %s", out, got, err, want)
		}
	}
}

func TestListedSaysWhyNoCardServes(t *testing.T) {
	t.Parallel()
	refused := &exec.ExitError{Stderr: []byte("error fetching identities: agent refused operation")}
	for want, result := range map[string]effecttest.Result{
		"lists no key of nano, spare: plug in":                           {Out: []byte("The agent has no identities.\n"), Err: effecttest.ExitError(1)},
		"lists no key of nano, spare":                                    {Out: []byte("ssh-ed25519 AAAAother x\n")},
		"start it by gpgconf --launch":                                   {Err: effecttest.ExitError(2)},
		"cannot list the keys":                                           {Err: refused},
		"cannot list the keys of gpg's agent: context deadline exceeded": {Err: context.DeadlineExceeded},
	} {
		if got, err := listed(t, result); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("Listed = %v, %v; want an error with %q", got, err, want)
		}
	}
}
