package aptcache

import (
	"context"
	"slices"
	"testing"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/engine/core/step"
)

// settle plans rs whole, as a run does, applies the plan, and gives the changes' headlines.
func settle(rs []resource.Resource) ([]string, error) {
	g := resource.Group{Parts: rs}
	p, err := g.Plan(context.Background())
	if err != nil {
		return nil, err
	}
	var got []string
	for _, c := range p.Changes {
		got = append(got, step.Headline(c))
	}
	return got, g.Apply(context.Background(), p)
}

// Each guest's socket is enabled and started; a gone guest's socket and proxy stop, and a
// second run plans nothing.
func TestGuestsStartsEachGuestsSocketAndStopsAGonesOne(t *testing.T) {
	m := effecttest.NewMachine()
	m.Dirs[socketsWants] = 0o755
	m.Links[socketsWants+"/ws-apt-cache@gone.socket"] = "/etc/systemd/system/ws-apt-cache@.socket"
	m.Links[socketsWants+"/ws-ssh-agent@other.socket"] = "/etc/systemd/system/ws-ssh-agent@.socket"
	u := &effecttest.Units{States: map[string]effect.UnitState{
		"ws-apt-cache@gone.socket": {Enabled: true, Active: true}, "ws-apt-cache@gone.service": {Active: true},
	}}
	rs, err := Guests(m, u, []string{"ci", "lab"})
	if err != nil {
		t.Fatal(err)
	}
	got, err := settle(rs)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"enable ws-apt-cache@ci.socket", "start ws-apt-cache@ci.socket", "enable ws-apt-cache@lab.socket",
		"start ws-apt-cache@lab.socket", "disable ws-apt-cache@gone.socket", "stop ws-apt-cache@gone.socket", "stop ws-apt-cache@gone.service"}
	if !slices.Equal(got, want) {
		t.Errorf("plan %q, want %q", got, want)
	}
	delete(m.Links, socketsWants+"/ws-apt-cache@gone.socket")
	rs, err = Guests(m, u, []string{"ci", "lab"})
	if err != nil {
		t.Fatal(err)
	}
	if got, err := settle(rs); err != nil || len(got) != 0 {
		t.Errorf("second plan %q, %v; want nothing", got, err)
	}
}

func TestStopGuestStopsTheSocketThenTheProxy(t *testing.T) {
	u := &effecttest.Units{}
	if err := StopGuest(context.Background(), u, "old"); err != nil {
		t.Fatal(err)
	}
	want := []string{"disable ws-apt-cache@old.socket", "stop ws-apt-cache@old.socket", "stop ws-apt-cache@old.service"}
	if !slices.Equal(u.Calls, want) {
		t.Errorf("calls %q, want %q", u.Calls, want)
	}
}
