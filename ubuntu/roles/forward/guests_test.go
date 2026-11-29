package forward

import (
	"context"
	"slices"
	"testing"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/engine/core/step"
)

// settle plans and applies rs, and gives the changes' headlines.
func settle(rs []resource.Resource) ([]string, error) {
	var got []string
	for _, r := range rs {
		cs, err := r.Plan(context.Background())
		if err != nil {
			return got, err
		}
		for _, c := range cs {
			if err := c.Apply(context.Background()); err != nil {
				return got, err
			}
			got = append(got, step.Headline(c))
		}
	}
	return got, nil
}

// Each guest's socket is enabled and started; a gone guest's socket and forwarder stop, and a
// second run plans nothing.
func TestGuestsStartsEachGuestsSocketAndStopsAGonesOne(t *testing.T) {
	m := effecttest.NewMachine()
	m.Dirs[socketsWants] = 0o755
	m.Links[socketsWants+"/ws-forward@gone.socket"] = unitsDir + "/ws-forward@.socket"
	m.Links[socketsWants+"/ws-agent@other.socket"] = unitsDir + "/ws-agent@.socket"
	u := &effecttest.Units{States: map[string]effect.UnitState{
		"ws-forward@gone.socket": {Enabled: true, Active: true}, "ws-forward@gone.service": {Active: true},
	}}
	rs, err := Guests(m, u, []string{"ci", "lab"})
	if err != nil {
		t.Fatal(err)
	}
	got, err := settle(rs)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"enable ws-forward@ci.socket", "start ws-forward@ci.socket", "enable ws-forward@lab.socket",
		"start ws-forward@lab.socket", "disable ws-forward@gone.socket", "stop ws-forward@gone.socket", "stop ws-forward@gone.service"}
	if !slices.Equal(got, want) {
		t.Errorf("plan %q, want %q", got, want)
	}
	delete(m.Links, socketsWants+"/ws-forward@gone.socket")
	rs, err = Guests(m, u, []string{"ci", "lab"})
	if err != nil {
		t.Fatal(err)
	}
	if got, err := settle(rs); err != nil || len(got) != 0 {
		t.Errorf("second plan %q, %v; want nothing", got, err)
	}
}

func TestStopGuestStopsTheSocketThenTheForwarder(t *testing.T) {
	u := &effecttest.Units{}
	if err := StopGuest(context.Background(), u, "old"); err != nil {
		t.Fatal(err)
	}
	want := []string{"disable ws-forward@old.socket", "stop ws-forward@old.socket", "stop ws-forward@old.service"}
	if !slices.Equal(u.Calls, want) {
		t.Errorf("calls %q, want %q", u.Calls, want)
	}
}
