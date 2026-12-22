package incus

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// While a guest stops, Incus may list it by its name and the status Error alone. Its query still
// reads its keys, and the status Running.
func TestAStoppingGuestIsReadByItsQuery(t *testing.T) {
	t.Parallel()
	const stopping = `[{"name":"lab","status":"Error"}]`
	var held []json.RawMessage
	if err := json.Unmarshal([]byte(heldGuest), &held); err != nil {
		t.Fatal(err)
	}
	m := effecttest.NewMachine()
	m.Results[guestList] = effecttest.Result{Out: []byte(stopping)}
	m.Results["incus query /1.0/instances/lab"] = effecttest.Result{Out: held[1]}
	if changes, err := Guest(m, lab, 900001, false, guestAlias).Plan(t.Context()); err != nil || len(changes) != 0 {
		t.Errorf("changes = %v, err = %v, want none: the query holds each declared key", changes, err)
	}

	for name, answer := range map[string]effecttest.Result{
		"a failed query":      {Err: errors.New("incus: the daemon is down")},
		"another's answer":    {Out: held[0]},
		"an answer of no use": {Out: []byte("Name: lab\n")},
	} {
		m := effecttest.NewMachine()
		m.Results[guestList] = effecttest.Result{Out: []byte(stopping)}
		m.Results["incus query /1.0/instances/lab"] = answer
		changes, err := Guest(m, lab, 900001, false, guestAlias).Plan(t.Context())
		if err == nil || !strings.HasPrefix(err.Error(), "the guest lab: incus cannot read it now: run again") || strings.Contains(err.Error(), "remove") {
			t.Errorf("%s: changes = %v, err = %v, want the run to be made again, and no advice to remove the guest", name, changes, err)
		}
	}
}
