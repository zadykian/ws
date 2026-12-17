package daemon

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
)

func TestEveryOperationDeclaresItsScope(t *testing.T) {
	t.Parallel()
	seen := map[string]bool{}
	for _, op := range operations() {
		if seen[op.Name] {
			t.Errorf("the operation %s is listed twice", op.Name)
		}
		seen[op.Name] = true
		if op.Scope < OnNone || op.Scope > OnRoot {
			t.Errorf("%s declares scope %d", op.Name, op.Scope)
		}
		if op.Scope == OnSubtree && !op.needsTree {
			t.Errorf("%s acts on a subtree and reads no tree to check its names on", op.Name)
		}
	}
	for i := 1; i < len(operations()); i++ {
		if operations()[i-1].Name >= operations()[i].Name {
			t.Errorf("operations are not sorted by name at %s", operations()[i].Name)
		}
	}
}

// foreignForms says how each operation on a subtree takes a name.
var foreignForms = map[string]func(name string) json.RawMessage{
	wire.OpExec:   func(name string) json.RawMessage { return json.RawMessage(`{"name":"` + name + `"}`) },
	wire.OpRemove: func(name string) json.RawMessage { return json.RawMessage(`{"name":"` + name + `"}`) },
	wire.OpStart:  func(name string) json.RawMessage { return json.RawMessage(`{"name":"` + name + `"}`) },
	wire.OpStop:   func(name string) json.RawMessage { return json.RawMessage(`{"name":"` + name + `"}`) },
}

// Each operation on a subtree refuses a sibling's name, as it refuses a missing one, before its
// code runs. An operation that has no form here fails the test, so a new one cannot skip the check.
func TestEveryOperationRefusesAForeignName(t *testing.T) {
	t.Parallel()
	tree := treeOf(t, family(t))
	for _, op := range operations() {
		if op.Scope != OnSubtree {
			continue
		}
		form, ok := foreignForms[op.Name]
		if !ok {
			t.Errorf("%s acts on a subtree and has no form of a foreign name in foreignForms", op.Name)
			continue
		}
		for _, name := range []string{"b-1", "a-2", "ghost"} {
			call := &Call{Caller: Caller{Name: "a-1"}, Tree: tree}
			if _, err := op.run(call, form(name)); !errors.Is(err, errNotFound) {
				t.Errorf("%s on %s = %v, want the fail of a name that is not there", op.Name, name, err)
			}
		}
	}
}

// A handler runs after the check alone, and a request's own fields name no caller.
func TestHandleChecksBeforeItRuns(t *testing.T) {
	t.Parallel()
	type args struct {
		Name string `json:"name"`
	}
	ran := false
	op := Handle("probe", OnSubtree, func(a *args) []*string { return []*string{&a.Name} }, func(c *Call, a args) (any, error) {
		ran = true
		return c.Caller.Name + ">" + a.Name, nil
	})
	call := &Call{Caller: Caller{Name: "a"}, Tree: treeOf(t, family(t))}
	if _, err := op.run(call, json.RawMessage(`{"name":"b-1"}`)); !errors.Is(err, errNotFound) || ran {
		t.Errorf("a foreign name: %v, ran %v", err, ran)
	}
	if _, err := op.run(call, json.RawMessage(`{"name":"a-1","caller":"b"}`)); err == nil || ran {
		t.Errorf("a field that names a caller: %v, ran %v", err, ran)
	}
	var f wire.Fail
	if _, err := op.run(call, json.RawMessage(`[1]`)); !errors.As(err, &f) || f.Code != "bad-request" || ran {
		t.Errorf("arguments of another shape: %v, want a bad-request", err)
	}
	if got, err := op.run(call, json.RawMessage(`{"name":"a-1"}`)); err != nil || got != "a>a-1" || !ran {
		t.Errorf("a subtree's fork: %v, %v", got, err)
	}
}

// A label stands where a fork's name does: the operation gets the fork's name, and a label of
// another guest's fork reaches nothing.
func TestLabelStandsForAName(t *testing.T) {
	t.Parallel()
	type args struct {
		Name string `json:"name"`
	}
	op := Handle("probe", OnSubtree, func(a *args) []*string { return []*string{&a.Name} }, func(_ *Call, a args) (any, error) {
		return a.Name, nil
	})
	tree := treeOf(t, family(t))
	for _, tc := range []struct {
		caller Caller
		word   string
		want   string
	}{
		{Caller{Name: "a"}, "first", "a-1"},
		{Caller{Name: "a"}, "a-1", "a-1"},
		{Caller{Root: true}, "a-1", "a-1"},
	} {
		got, err := op.run(&Call{Caller: tc.caller, Tree: tree}, json.RawMessage(`{"name":"`+tc.word+`"}`))
		if err != nil || got != tc.want {
			t.Errorf("%+v names %s: %v, %v, want %s", tc.caller, tc.word, got, err, tc.want)
		}
	}
	for _, caller := range []Caller{{Name: "b"}, {Name: "a-1"}, {Root: true}} {
		if _, err := op.run(&Call{Caller: caller, Tree: tree}, json.RawMessage(`{"name":"first"}`)); !errors.Is(err, errNotFound) {
			t.Errorf("%+v names first: %v, want the fail of a name that is not there", caller, err)
		}
	}
	// An unlabelled fork's label is empty, and an empty word names none.
	if got, err := op.run(&Call{Caller: Caller{Name: "a"}, Tree: tree}, json.RawMessage(`{"name":""}`)); !errors.Is(err, errNotFound) {
		t.Errorf("a names the empty word: %v, %v, want the fail of a name that is not there", got, err)
	}
}

func TestAnOperationOnASubtreeMustNameItsTargets(t *testing.T) {
	t.Parallel()
	defer func() {
		if recover() == nil {
			t.Error("Handle took an operation on a subtree that names none")
		}
	}()
	Handle("bad", OnSubtree, nil, func(*Call, struct{}) (any, error) { return nil, nil })
}
