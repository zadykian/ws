package sshagent

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

func TestKeysWritesAMissingPubFromItsSeal(t *testing.T) {
	t.Parallel()
	m, u := keysMachine(false), &effecttest.Units{}
	if _, err := settle(m, u, "ci"); err != nil {
		t.Fatal(err)
	}
	pub := m.Files[ciDir+"/sign.pub"]
	delete(m.Files, ciDir+"/sign.pub")
	got, err := settle(m, u, "ci")
	if want := []string{"write " + ciDir + "/sign.pub from its key"}; err != nil || !slices.Equal(got, want) {
		t.Fatalf("plan %q, %v; want %q", got, err, want)
	}
	if string(m.Files[ciDir+"/sign.pub"]) != string(pub) {
		t.Errorf("sign.pub %q, want %q again", m.Files[ciDir+"/sign.pub"], pub)
	}
}

func TestKeysWritesAPubThatDiffersFromItsKey(t *testing.T) {
	t.Parallel()
	m, u := keysMachine(false), &effecttest.Units{}
	if _, err := settle(m, u, "ci"); err != nil {
		t.Fatal(err)
	}
	pub := string(m.Files[ciDir+"/sign.pub"])
	m.Files[ciDir+"/sign.pub"] = m.Files[hostDir+"/deploy.pub"]
	got, err := settle(m, u, "ci")
	if want := []string{"write " + ciDir + "/sign.pub from its key"}; err != nil || !slices.Equal(got, want) {
		t.Fatalf("plan %q, %v; want %q", got, err, want)
	}
	if string(m.Files[ciDir+"/sign.pub"]) != pub {
		t.Errorf("sign.pub %q, want the key's own %q", m.Files[ciDir+"/sign.pub"], pub)
	}
	if got, err := settle(m, u, "ci"); err != nil || got != nil {
		t.Errorf("the run after: %q, %v; want nothing", got, err)
	}
}

func TestKeysFailsOnASealThatDoesNotOpen(t *testing.T) {
	t.Parallel()
	for name, result := range map[string]effecttest.Result{
		"a refusal":  {Err: errors.New("systemd-creds: exit status 1")},
		"no ssh key": {Out: []byte("another text")},
	} {
		m, u := keysMachine(true), &effecttest.Units{}
		if _, err := settle(m, u, "ci"); err != nil {
			t.Fatal(err)
		}
		made, pub := len(m.Inputs), string(m.Files[ciDir+"/sign.pub"])
		openSeals(m)
		m.Results[opens(ciDir+"/sign.cred")] = result
		got, err := run(m, u, "ci")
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

// stopUnits notes at each stop whether ci's seal was there already, and fails the stop with err.
type stopUnits struct {
	*effecttest.Units
	m      *effecttest.Machine
	err    error
	sealed []bool
}

func (u *stopUnits) Stop(ctx context.Context, name string) error {
	_, sealed := u.m.Files[ciDir+"/sign.cred"]
	u.sealed = append(u.sealed, sealed)
	if u.err != nil {
		return u.err
	}
	return u.Units.Stop(ctx, name)
}

// An agent loads its key once, so one that runs stops before its new seal is written. Where the stop
// fails, the next run finds no seal, and stops the agent then.
func TestKeysStopsARunningAgentBeforeItsNewSeal(t *testing.T) {
	t.Parallel()
	m := keysMachine(false)
	u := &stopUnits{m: m, err: errors.New("the job failed"),
		Units: &effecttest.Units{States: map[string]effect.UnitState{"ws-ssh-agent@ci.service": {Active: true}}}}
	if _, err := settle(m, u, "ci"); !errors.Is(err, u.err) {
		t.Fatalf("a stop that fails: %v, want its error", err)
	}
	if _, sealed := m.Files[ciDir+"/sign.cred"]; sealed {
		t.Error("a stop that fails left a seal, which the next run takes for the agent's")
	}
	u.err = nil
	if _, err := settle(m, u, "ci"); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(u.sealed, []bool{false, false}) || !slices.Contains(u.Calls, "stop ws-ssh-agent@ci.service") {
		t.Errorf("seal there at each stop %v, calls %q; want a stop in each run, before the seal", u.sealed, u.Calls)
	}
	if _, sealed := m.Files[ciDir+"/sign.cred"]; !sealed {
		t.Error("the run after made no seal")
	}
}
