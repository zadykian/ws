package guestsockets

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/engine/core/step"
)

const proxy = Prefix("ws-proxy")

// linkedUnits are systemd's units over m. An enable writes the socket's link and a disable takes it
// away, as systemd's do, and the stop of the unit stuck fails.
type linkedUnits struct {
	*effecttest.Units
	m     *effecttest.Machine
	stuck string
}

func (u *linkedUnits) Enable(ctx context.Context, names ...string) error {
	for _, n := range names {
		u.m.Links[wantsDir+"/"+n] = "/etc/systemd/system/" + n
	}
	return u.Units.Enable(ctx, names...)
}

func (u *linkedUnits) Disable(ctx context.Context, names ...string) error {
	for _, n := range names {
		delete(u.m.Links, wantsDir+"/"+n)
	}
	return u.Units.Disable(ctx, names...)
}

func (u *linkedUnits) Stop(ctx context.Context, name string) error {
	if name == u.stuck {
		return errors.New("busy")
	}
	return u.Units.Stop(ctx, name)
}

// goneMachine runs the units of the guest gone, and holds links that stand for no guest of proxy's.
func goneMachine() (*effecttest.Machine, *linkedUnits) {
	m := effecttest.NewMachine()
	m.Dirs[wantsDir] = 0o755
	for _, w := range []string{"ws-proxy@gone.socket", "ws-proxy@Not_A_Guest.socket", "ws-proxy@timer.timer", "ws-other@other.socket"} {
		m.Links[wantsDir+"/"+w] = "/etc/systemd/system/" + w
	}
	return m, &linkedUnits{m: m, Units: &effecttest.Units{States: map[string]effect.UnitState{
		"ws-proxy@gone.socket": {Enabled: true, Active: true}, "ws-proxy@gone.service": {Active: true},
	}}}
}

// settle plans proxy's units of guests whole, as a run does, applies the plan, and gives the
// changes' headlines.
func settle(m effect.Machine, u effect.Units, guests ...string) ([]string, error) {
	rs, err := proxy.Units(m, u, guests)
	if err != nil {
		return nil, err
	}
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

func TestUnitsStartEachGuestsSocketAndStopAGonesOne(t *testing.T) {
	t.Parallel()
	m, u := goneMachine()
	if got, err := proxy.enabled(m); err != nil || !slices.Equal(got, []string{"gone"}) {
		t.Errorf("enabled %q, %v; want gone alone", got, err)
	}
	got, err := settle(m, u, "ci", "lab")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"enable ws-proxy@ci.socket", "start ws-proxy@ci.socket", "enable ws-proxy@lab.socket", "start ws-proxy@lab.socket",
		"stop ws-proxy@gone.socket", "stop ws-proxy@gone.service", "disable ws-proxy@gone.socket"}
	if !slices.Equal(got, want) {
		t.Errorf("plan %q, want %q", got, want)
	}
	if got, err := settle(m, u, "ci", "lab"); err != nil || len(got) != 0 {
		t.Errorf("second plan %q, %v; want nothing", got, err)
	}
}

func TestUnitsPlanAgainWhatAFailedStopLeft(t *testing.T) {
	t.Parallel()
	for stuck, want := range map[string][]string{
		"ws-proxy@gone.socket":  {"stop ws-proxy@gone.socket", "stop ws-proxy@gone.service", "disable ws-proxy@gone.socket"},
		"ws-proxy@gone.service": {"stop ws-proxy@gone.service", "disable ws-proxy@gone.socket"},
	} {
		m, u := goneMachine()
		u.stuck = stuck
		if _, err := settle(m, u); err == nil || !strings.Contains(err.Error(), "busy") {
			t.Errorf("%s stuck: the first run = %v, want its failure", stuck, err)
		}
		u.stuck = ""
		if got, err := settle(m, u); err != nil || !slices.Equal(got, want) {
			t.Errorf("%s stuck: the second plan %q, %v; want %q", stuck, got, err, want)
		}
		if got, err := settle(m, u); err != nil || len(got) != 0 {
			t.Errorf("%s stuck: the third plan %q, %v; want nothing", stuck, got, err)
		}
	}
}

func TestStopDisablesTheSocketLast(t *testing.T) {
	t.Parallel()
	for stuck, want := range map[string][]string{
		"":                      {"stop ws-proxy@gone.socket", "stop ws-proxy@gone.service", "disable ws-proxy@gone.socket"},
		"ws-proxy@gone.socket":  nil,
		"ws-proxy@gone.service": {"stop ws-proxy@gone.socket"},
	} {
		m, u := goneMachine()
		u.stuck = stuck
		if err := proxy.Stop(context.Background(), u, "gone"); (err != nil) != (stuck != "") {
			t.Errorf("%q stuck: Stop = %v", stuck, err)
		}
		if !slices.Equal(u.Calls, want) {
			t.Errorf("%q stuck: calls %q, want %q", stuck, u.Calls, want)
		}
		if left, err := proxy.Left(m, "gone"); err != nil || left != (stuck != "") {
			t.Errorf("%q stuck: Left = %v, %v", stuck, left, err)
		}
	}
}
