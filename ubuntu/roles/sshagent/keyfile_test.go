package sshagent

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

func TestKeysWritesAMissingPubFromItsSeal(t *testing.T) {
	t.Parallel()
	m := keysMachine(false)
	if _, err := settle(m, "ci"); err != nil {
		t.Fatal(err)
	}
	pub := m.Files[ciDir+"/sign.pub"]
	delete(m.Files, ciDir+"/sign.pub")
	got, err := settle(m, "ci")
	if want := []string{"write " + ciDir + "/sign.pub from its key"}; err != nil || !slices.Equal(got, want) {
		t.Fatalf("plan %q, %v; want %q", got, err, want)
	}
	if string(m.Files[ciDir+"/sign.pub"]) != string(pub) {
		t.Errorf("sign.pub %q, want %q again", m.Files[ciDir+"/sign.pub"], pub)
	}
}

func TestKeysWritesAPubThatDiffersFromItsKey(t *testing.T) {
	t.Parallel()
	m := keysMachine(false)
	if _, err := settle(m, "ci"); err != nil {
		t.Fatal(err)
	}
	pub := string(m.Files[ciDir+"/sign.pub"])
	m.Files[ciDir+"/sign.pub"] = m.Files[hostDir+"/deploy.pub"]
	got, err := settle(m, "ci")
	if want := []string{"write " + ciDir + "/sign.pub from its key"}; err != nil || !slices.Equal(got, want) {
		t.Fatalf("plan %q, %v; want %q", got, err, want)
	}
	if string(m.Files[ciDir+"/sign.pub"]) != pub {
		t.Errorf("sign.pub %q, want the key's own %q", m.Files[ciDir+"/sign.pub"], pub)
	}
	if got, err := settle(m, "ci"); err != nil || got != nil {
		t.Errorf("the run after: %q, %v; want nothing", got, err)
	}
}

func TestKeysFailsOnASealThatDoesNotOpen(t *testing.T) {
	t.Parallel()
	for name, result := range map[string]effecttest.Result{
		"a refusal":  {Err: errors.New("systemd-creds: exit status 1")},
		"no ssh key": {Out: []byte("another text")},
	} {
		m := keysMachine(true)
		if _, err := settle(m, "ci"); err != nil {
			t.Fatal(err)
		}
		made, pub := len(m.Inputs), string(m.Files[ciDir+"/sign.pub"])
		openSeals(m)
		m.Results[openSign] = result
		got, err := run(m, "ci")
		if len(m.Inputs) != made || string(m.Files[ciDir+"/sign.cred"]) != "c2VhbGVk\n" || string(m.Files[ciDir+"/sign.pub"]) != pub {
			t.Errorf("%s: the run made a new key over the seal", name)
		}
		if err == nil {
			t.Fatalf("%s: the run passed with %q, want it failed", name, got)
		}
		for _, want := range []string{ciDir + "/sign.cred", "remove it and its .pub, run ws ubuntu host setup, then enroll again",
			"ubuntu/runbook.md#the-keys-reset"} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("%s: %v, want it to name %q", name, err, want)
			}
		}
	}
}
