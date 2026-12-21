package object_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// An entry that the list gives in part is compared and edited as Reread reads it.
func TestAnObjectListedInPartIsReadAgain(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Results[listLine] = effecttest.Result{Out: []byte(`[{"name":"other"},{"name":"ws-egress","status":"Error"}]`)}
	whole := `{"name":"ws-egress","description":"the egress","config":{"size":1000000}}`
	var listed []any
	o := acl(m, map[string]any{"description": "the egress", "config": map[string]any{"size": "1000000"}})
	o.Reread = func(_ context.Context, have map[string]any) ([]byte, error) {
		listed = append(listed, have["name"], have["status"])
		return []byte(whole), nil
	}
	if changes := plan(t, o); len(changes) != 0 {
		t.Errorf("changes = %v, want none: the object read again holds each key", changes)
	}
	if !slices.Equal(listed, []any{"ws-egress", "Error"}) {
		t.Errorf("read again = %v, want the entry of ws-egress alone", listed)
	}
	whole = `{"name":"ws-egress","description":"old","config":{"size":1000000}}`
	changes := plan(t, o)
	if len(changes) != 1 {
		t.Fatalf("changes = %v, want one edit", changes)
	}
	if head, _, _ := strings.Cut(changes[0].String(), "\n"); head != "edit the network ACL ws-egress: description" {
		t.Errorf("first line = %q", head)
	}
}

func TestAnObjectThatRereadLeavesIsReadAsListed(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Results[listLine] = effecttest.Result{Out: []byte(oneACL)}
	o := acl(m, declared())
	o.Reread = func(context.Context, map[string]any) ([]byte, error) { return nil, nil }
	if changes := plan(t, o); len(changes) != 0 {
		t.Errorf("changes = %v, want none", changes)
	}
}

func TestAFailedRereadFailsThePlan(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		out  string
		err  error
		want string
	}{
		"an error":  {err: errors.New("it stops"), want: "the network ACL ws-egress: it stops"},
		"no object": {out: "[]", want: "the network ACL ws-egress: its second read is no JSON object"},
	} {
		m := effecttest.NewMachine()
		m.Results[listLine] = effecttest.Result{Out: []byte(oneACL)}
		o := acl(m, declared())
		o.Reread = func(context.Context, map[string]any) ([]byte, error) { return []byte(c.out), c.err }
		if changes, err := o.Plan(t.Context()); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: changes = %v, err = %v, want %q", name, changes, err, c.want)
		}
	}
}
